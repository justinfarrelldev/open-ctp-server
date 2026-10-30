package service

import (
	"context"
	"database/sql/driver"
	"fmt"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func ordinaryBodyFactJSON(id, actor string) string {
	return fmt.Sprintf(`{"turn":1,"player_id":%q,"command_id":%q,"command_type":"set-public-works-rate","event_type":"government.public_works_rate_changed","command_payload":{"public_works_percent":58},"body_payload":{"public_works_percent":58}}`, actor, id)
}
func ordinaryBodyEntry(ordinal int, id, actor string) string {
	return fmt.Sprintf(`{"actor_ordinal":%d,"observation":%s}`, ordinal, ordinaryBodyFactJSON(id, actor))
}
func ordinaryBodyRow(state engine.State, seq, count int64, entries string) []driver.Value {
	row := cityHistoryRow(state, seq, count, entries)
	if count > 0 {
		row[5] = engine.AIOrdinaryBodyObservationVersion
	}
	return row
}

// Accepted actual body chronology, not current-value equality. Parent2 contains
// two own bodies; actor ordinal0 must survive restart after ordinal1 overwrites
// its scalar setting. The page frontier is immutable5 and privacy-filtered.
func TestOrdinaryBodyHistoryFixedFrontierPartialParentAndStrictFacts(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	state.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	rows := cityHistoryRows()
	rows.AddRow(ordinaryBodyRow(state, 1, 0, `[]`)...)
	rows.AddRow(ordinaryBodyRow(state, 2, 2, `[`+ordinaryBodyEntry(0, "first", "account-7")+`,`+ordinaryBodyEntry(1, "second", "account-7")+`]`)...)
	for seq := int64(3); seq <= 5; seq++ {
		rows.AddRow(ordinaryBodyRow(state, seq, 0, `[]`)...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WithArgs(int64(44), "account-7", int64(1), int64(5), 32, int64(0), -1, 2).WillReturnRows(rows)
	page, err := NewAIGateway(svc).OrdinaryBodyObservationHistory(context.Background(), 44, "account-7", 5, ai.OrdinaryBodyHistoryCursor{ActorOrdinal: -1}, 1)
	if err != nil || page.Complete || len(page.Bodies) != 1 || page.Bodies[0].Observation.CommandID != "first" || page.Next.Sequence != 2 || page.Next.ActorOrdinal != 0 {
		t.Fatalf("body page=%+v err=%v", page, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(string) string{
		func(s string) string { return strings.Replace(s, "account-7", "account-8", 1) },
		func(s string) string {
			return strings.Replace(s, `"event_type":"government.public_works_rate_changed"`, `"event_type":"command.queued"`, 1)
		},
		func(s string) string {
			return strings.Replace(s, `"body_payload":{"public_works_percent":58}`, `"body_payload":{"public_works_percent":37}`, 1)
		},
		func(s string) string {
			return strings.Replace(s, `"command_payload":{"public_works_percent":58}`, `"command_payload":{"public_works_percent":null}`, 1)
		},
		func(s string) string { return strings.Replace(s, `"turn":1`, `"turn":1,"ordinal":7`, 1) },
	} {
		if _, err := admitActorOrdinaryBodyFact([]byte(mutate(ordinaryBodyFactJSON("x", "account-7"))), "account-7", 0, 1); err == nil {
			t.Fatal("malformed/foreign/mismatched body admitted")
		}
	}
}

func TestOrdinaryBodyHistoryRequiresExplicitPolicyBeforeReadingJournal(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	if _, err := NewAIGateway(svc).OrdinaryBodyObservationHistory(context.Background(), 44, "account-7", 5, ai.OrdinaryBodyHistoryCursor{ActorOrdinal: -1}, 1); err == nil {
		t.Fatal("old absent body history certified")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
