package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func privateWork(t *testing.T, player string, sequence uint64, phase string) engine.AIPlayerWork {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"schema": engine.AIControllerVersion, "phase": phase})
	work, err := engine.NewAIPlayerWork(player, 1, sequence, raw)
	if err != nil {
		t.Fatal(err)
	}
	return work
}
func privateWorkState() engine.State {
	s := testState()
	s.Players[0].Controller = engine.ControllerAI
	s.AIControl = &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: s.Rules.ContentHash, CatalogHash: strings.Repeat("a", 64)}
	return s
}
func privateWorkRequest(t *testing.T) CommandRequest {
	r := request()
	r.AI = &engine.AIWorkTransition{Next: privateWork(t, "7", 1, "PRIVATE_SCHEDULER_CANARY")}
	return r
}
func expectAIAdmission(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(lockGameQuery)).WithArgs(int64(44)).WillReturnRows(sqlmock.NewRows([]string{"id", "status", "owner_account_id"}).AddRow(44, "started", nil))
	mock.ExpectQuery(regexp.QuoteMeta(lockAIPlayerQuery)).WithArgs(int64(44), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "controller_kind"}).AddRow(7, "ai"))
}

type privateWorkAggregate struct{ hash string }

func (m privateWorkAggregate) Match(value driver.Value) bool {
	var raw []byte
	switch v := value.(type) {
	case string:
		raw = []byte(v)
	case []byte:
		raw = v
	default:
		return false
	}
	state, err := engine.DecodeCanonicalStateJSON(raw)
	return err == nil && state.Revision == 1 && state.AIControl != nil && len(state.AIControl.Players) == 1 && state.AIControl.Players[0].ContentHash == m.hash
}

func TestAIWorkReceiptDigestBindsPrivateTransitionWithoutChangingLegacy(t *testing.T) {
	// Purpose: a retry cannot substitute new private work behind an identical
	// visible action/idempotency key. Nil work preserves pre-existing hashes.
	legacy := request()
	raw, _ := json.Marshal(struct {
		GameID           int64           `json:"game_id"`
		ExpectedRevision int64           `json:"expected_revision"`
		CommandID        string          `json:"command_id"`
		Type             string          `json:"type"`
		Payload          json.RawMessage `json:"payload"`
	}{legacy.GameID, legacy.ExpectedRevision, legacy.CommandID, legacy.Type, canonicalPayload(legacy.Payload)})
	sum := sha256.Sum256(raw)
	if payloadHash(legacy) != hex.EncodeToString(sum[:]) {
		t.Fatal("old receipt digest changed")
	}
	first := privateWorkRequest(t)
	second := privateWorkRequest(t)
	second.AI.Next = privateWork(t, "7", 1, "another-phase")
	if payloadHash(first) == payloadHash(legacy) || payloadHash(first) == payloadHash(second) {
		t.Fatal("receipt does not bind checkpoint")
	}
}
func TestAIWorkHumanCannotSubmitPrivateWork(t *testing.T) {
	svc, mock := newMockService(t)
	_, err := svc.ExecuteCommand(context.Background(), testSession(), privateWorkRequest(t))
	if StatusCode(err) != 403 {
		t.Fatalf("human private work status=%d err=%v", StatusCode(err), err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestAIWorkCommitsWithOrdinaryReceiptAndRollsBackOnWriteFailure(t *testing.T) {
	// Purpose: inspect the actual aggregate SQL argument, then fail persistence
	// after aggregate+receipt writes to prove there is no second AI-state commit.
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rollback"}[fail], func(t *testing.T) {
			svc, mock := newMockService(t)
			req := privateWorkRequest(t)
			expectAIAdmission(mock)
			mock.ExpectQuery(regexp.QuoteMeta(receiptQuery)).WillReturnError(sql.ErrNoRows)
			mock.ExpectQuery(regexp.QuoteMeta(aggregateForUpdateQuery)).WillReturnRows(aggregateRows(t, privateWorkState()))
			mock.ExpectExec(regexp.QuoteMeta(updateAggregateQuery)).WithArgs(privateWorkAggregate{req.AI.Next.ContentHash}, int64(1), int64(44), int64(0)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(regexp.QuoteMeta(insertReceiptQuery)).WillReturnResult(sqlmock.NewResult(0, 1))
			if fail {
				mock.ExpectExec(regexp.QuoteMeta(insertEventQuery)).WillReturnError(errors.New("injected event failure"))
				mock.ExpectRollback()
			} else {
				mock.ExpectExec(regexp.QuoteMeta(insertEventQuery)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(regexp.QuoteMeta(insertOutboxQuery)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(regexp.QuoteMeta(updateGameStatusQuery)).WithArgs("started", int64(44)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			result, err := NewAIGateway(svc).Submit(context.Background(), ai.Submission{GameID: req.GameID, ExpectedRevision: req.ExpectedRevision, IdempotencyKey: req.IdempotencyKey, CommandID: req.CommandID, ActorPlayerID: "account-7", Type: req.Type, Payload: req.Payload, AI: req.AI})
			if fail {
				if err == nil {
					t.Fatal("failed transaction accepted")
				}
			} else if err != nil || result.Revision != 1 {
				t.Fatalf("AI work submit=%+v %v", result, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestAIWorkCrossGameAndForeignActorRejectedBeforeWrite(t *testing.T) {
	for _, foreignGame := range []bool{false, true} {
		t.Run(map[bool]string{false: "foreign-actor", true: "cross-game"}[foreignGame], func(t *testing.T) {
			svc, mock := newMockService(t)
			req := privateWorkRequest(t)
			state := privateWorkState()
			if foreignGame {
				state.AIControl.GameID = 45
			} else {
				req.AI.Next.PlayerID = "account-8"
			}
			expectAIAdmission(mock)
			mock.ExpectQuery(regexp.QuoteMeta(receiptQuery)).WillReturnError(sql.ErrNoRows)
			mock.ExpectQuery(regexp.QuoteMeta(aggregateForUpdateQuery)).WillReturnRows(aggregateRows(t, state))
			mock.ExpectRollback()
			if _, err := svc.ExecuteAICommand(context.Background(), "account-7", req); err == nil {
				t.Fatal("foreign private work accepted")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestAIWorkReceiptRetryReturnsOriginalBytesAndRejectsSubstitution(t *testing.T) {
	// Purpose: the retry path does not touch the aggregate/checkpoint again, and
	// a changed checkpoint under the same receipt key is a real 409 conflict.
	req := privateWorkRequest(t)
	stored := []byte(`{"revision":1,"receipt_id":"key-1","event_cursor":1,"viewer_projection":{}}`)
	for _, change := range []bool{false, true} {
		t.Run(map[bool]string{false: "identical", true: "substituted"}[change], func(t *testing.T) {
			svc, mock := newMockService(t)
			expectAIAdmission(mock)
			digest := payloadHash(req)
			mock.ExpectQuery(regexp.QuoteMeta(receiptQuery)).WillReturnRows(sqlmock.NewRows([]string{"game_id", "actor_player_id", "idempotency_key", "payload_sha256", "result_json", "resulting_revision", "resulting_event_sequence"}).AddRow(44, 7, "key-1", digest, string(stored), 1, 1))
			candidate := req
			if change {
				copy := *req.AI
				copy.Next = privateWork(t, "7", 1, "changed")
				candidate.AI = &copy
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}
			result, err := svc.ExecuteAICommand(context.Background(), "account-7", candidate)
			if change {
				if StatusCode(err) != 409 {
					t.Fatalf("substitution err=%v", err)
				}
			} else if err != nil || !bytes.Equal(result.Receipt, stored) {
				t.Fatalf("retry bytes=%s err=%v", result.Receipt, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
