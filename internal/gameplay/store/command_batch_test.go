package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

func TestBatchWritesOneWorldAndRetainsEveryCommand(t *testing.T) {
	db, m := newSQLMock(t)
	m.ExpectBegin()
	tx, e := db.Beginx()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	a := fixtureAggregate()
	b := NewCommandBatch(tx, a)
	expect := func(query string) { m.ExpectExec(regexp.QuoteMeta(query)).WillReturnResult(sqlmock.NewResult(0, 1)) }
	encodes := 0
	final := []byte(`{"phase":"turn"}`)
	a.CanonicalStateJSON = nil
	for i := int64(1); i <= 2; i++ {
		a.Revision = i
		a.LastEventSequence = i
		expect(insertReceiptQuery)
		expect(insertAIExplorationStepQuery)
		expect(insertEventQuery)
		expect(insertOutboxQuery)
		receipt := CommandReceipt{GameID: a.GameID, ActorPlayerID: 7, IdempotencyKey: "key", PayloadSHA256: a.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: i, ResultingEventSequence: i}
		ev := Event{GameID: a.GameID, Sequence: i, Revision: i, ID: "event", Type: "turn", PayloadJSON: []byte(`{}`)}
		if err := b.Append(context.Background(), i-1, a, func() (*stateparts.World, error) {
			encodes++
			if i != 2 {
				t.Fatal("encoded intermediate world")
			}
			return stateparts.ReadWorld(final)
		}, receipt, []Event{ev}, AIExplorationStep{GameID: a.GameID, ActorPlayerID: 7, Sequence: i, CommandType: "move", DestinationTileID: "t0"}); err != nil {
			t.Fatal(err)
		}
	}
	m.ExpectExec("WITH advanced AS").WithArgs([]byte(`{"set":[{"section":"phase","member":"","payload":"turn","manifest":false}],"delete":[]}`), int64(2), a.GameID, int64(0), int64(2), int64(0)).WillReturnResult(sqlmock.NewResult(0, 1))
	world, err := b.Flush(context.Background())
	if err != nil || string(world.Bytes()) != string(final) {
		t.Fatalf("publishable frontier %v, error %v", world, err)
	}
	if encodes != 1 {
		t.Fatalf("encoded %d worlds", encodes)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBatchFlushFailureRequiresRollback(t *testing.T) {
	for _, reason := range []string{"encode", "CAS"} {
		t.Run(reason, func(t *testing.T) {
			db, m := newSQLMock(t)
			m.ExpectBegin()
			tx, err := db.Beginx()
			if err != nil {
				t.Fatal(err)
			}
			a := fixtureAggregate()
			b := NewCommandBatch(tx, a)
			base := a.CanonicalStateJSON
			a.CanonicalStateJSON = nil
			a.Revision++
			receipt := CommandReceipt{GameID: a.GameID, ActorPlayerID: 7, IdempotencyKey: "k", PayloadSHA256: a.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: a.Revision, ResultingEventSequence: a.LastEventSequence}
			m.ExpectExec(regexp.QuoteMeta(insertReceiptQuery)).WillReturnResult(sqlmock.NewResult(0, 1))
			failure := errors.New("encode error")
			err = b.Append(context.Background(), a.Revision-1, a, func() (*stateparts.World, error) {
				if reason == "encode" {
					return nil, failure
				}
				return stateparts.ReadWorld(base)
			}, receipt, nil)
			if err != nil {
				t.Fatal(err)
			}
			if reason == "CAS" {
				failure = ErrStaleRevision
				m.ExpectExec(regexp.QuoteMeta(writeStatePatchQuery)).WithArgs([]byte(`{"set":[],"delete":[]}`), a.LastEventSequence, a.GameID, a.Revision-1, a.Revision, a.LastEventSequence).WillReturnResult(sqlmock.NewResult(0, 0))
			}
			if world, err := b.Flush(context.Background()); world != nil || !errors.Is(err, failure) {
				t.Fatalf("flush = %v", err)
			}
			if world, err := b.Flush(context.Background()); world != nil || !errors.Is(err, ErrStaleRevision) {
				t.Fatal("failed batch reused")
			}
			m.ExpectRollback()
			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBatchRejectsEventGapBeforeWritingEvidence(t *testing.T) {
	db, m := newSQLMock(t)
	m.ExpectBegin()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	next := fixtureAggregate()
	batch := NewCommandBatch(tx, next)
	next.CanonicalStateJSON = nil
	next.Revision++
	next.LastEventSequence = 2
	receipt := CommandReceipt{GameID: next.GameID, ActorPlayerID: 7, IdempotencyKey: "gap", PayloadSHA256: next.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: next.Revision, ResultingEventSequence: next.LastEventSequence}
	event := Event{GameID: next.GameID, Sequence: 2, Revision: next.Revision, ID: "second", Type: "turn", PayloadJSON: []byte(`{}`)}
	err = batch.Append(context.Background(), 0, next, func() (*stateparts.World, error) { t.Fatal("encoded rejected state"); return nil, nil }, receipt, []Event{event})
	if err == nil || !strings.Contains(err.Error(), "continue from sequence 0") {
		t.Fatalf("skipped event 1: %v", err)
	}
	if _, err := batch.Flush(context.Background()); !errors.Is(err, ErrStaleRevision) {
		t.Fatalf("flushed rejected batch: %v", err)
	}
}
