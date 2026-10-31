package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func physicalHistoryEntry(ordinal int, actor, id string) string {
	return fmt.Sprintf(`{"actor_ordinal":%d,"observation":{"turn":1,"player_id":%q,"command_id":%q,"command_type":"sleep-unit","event_type":"unit.slept","command_payload":{"unit_id":"actor"},"own_before":[{"unit_id":"actor","tile_id":"home","movement":1,"health":1}],"own_after":[{"unit_id":"actor","tile_id":"home","movement":1,"health":1,"asleep":true}]}}`, ordinal, actor, id)
}
func TestActorPhysicalBodyHistoryBoundedDistinctCursorAndFixedFrontier(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	state.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
	state.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
	state.AIControl.PhysicalBodyHistoryVersion = engine.AIPhysicalBodyObservationVersion
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	rows := cityHistoryRows()
	for seq := int64(1); seq <= 5; seq++ {
		count, entries := int64(0), `[]`
		if seq == 2 {
			count = 2
			entries = `[` + physicalHistoryEntry(0, "account-7", "first") + `,` + physicalHistoryEntry(1, "account-7", "second") + `]`
		}
		values := cityHistoryRow(state, seq, count, entries)
		if count > 0 {
			values[5] = engine.AIPhysicalBodyObservationVersion
		}
		rows.AddRow(values...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WithArgs(int64(44), "account-7", int64(1), int64(5), 32, int64(0), -1, 2).WillReturnRows(rows)
	page, err := NewAIGateway(svc).PhysicalBodyObservationHistory(context.Background(), 44, "account-7", 5, ai.PhysicalBodyHistoryCursor{ActorOrdinal: -1}, 1)
	if err != nil || page.Complete || len(page.Bodies) != 1 || page.Bodies[0].Observation.CommandID != "first" || page.Next != (ai.PhysicalBodyHistoryCursor{Sequence: 2, ActorOrdinal: 0}) {
		t.Fatal("actual physical actor prefix lost", page, err)
	}
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	rows = cityHistoryRows()
	for seq := int64(2); seq <= 5; seq++ {
		count, entries := int64(0), `[]`
		if seq == 2 {
			count = 2
			entries = `[` + physicalHistoryEntry(1, "account-7", "second") + `]`
		}
		values := cityHistoryRow(state, seq, count, entries)
		if count > 0 {
			values[5] = engine.AIPhysicalBodyObservationVersion
		}
		rows.AddRow(values...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(rows)
	next, err := NewAIGateway(svc).PhysicalBodyObservationHistory(context.Background(), 44, "account-7", 5, page.Next, 2)
	if err != nil || !next.Complete || len(next.Bodies) != 1 || next.Bodies[0].Observation.CommandID != "second" {
		t.Fatal("immutable older body's own history skipped/replayed", next, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestActorPhysicalBodyHistoryRejectsUnboundProfileEvenAtEmptyFrontier(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	state.EventSequence = 0
	state.Revision = 0
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	if _, err := NewAIGateway(svc).PhysicalBodyObservationHistory(context.Background(), 44, "account-7", 0, ai.PhysicalBodyHistoryCursor{ActorOrdinal: -1}, 1); err == nil {
		t.Fatal("legacy complete empty history certified physical baseline")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestActorRejectionHistoryCannotAdmitNewPhysicalMetadataUnderLegacyProfile(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	rows := cityHistoryRows()
	for seq := int64(1); seq <= 5; seq++ {
		count, entry := int64(0), `[]`
		if seq == 2 {
			count = 1
			entry = `[{"actor_ordinal":0,"observation":{"player_id":"account-7","command_type":"sleep-unit","physical_body_request":{"version":"ctp2-ai-own-physical-bodies-v1","payload":{"unit_id":"actor"}},"notification":{"id":"order-rejected:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","player_id":"account-7","kind":"order.rejected","turn":1,"command_id":"actual-sleep"}}}]`
		}
		values := cityHistoryRow(state, seq, count, entry)
		if count > 0 {
			values[5] = engine.AIRejectionObservationVersion
		}
		rows.AddRow(values...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(rows)
	if _, err := NewAIGateway(svc).RejectionObservationHistory(context.Background(), 44, "account-7", 5, ai.RejectionHistoryCursor{ActorOrdinal: -1}, 128); err == nil {
		t.Fatal("new rejected physical proof admitted by unchanged legacy history policy")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestActorPhysicalBodyHistoryClosedTypedFramesDoNotInventZerosOrActorProof(t *testing.T) {
	var entry struct {
		Observation json.RawMessage `json:"observation"`
	}
	if err := json.Unmarshal([]byte(physicalHistoryEntry(0, "account-7", "actual")), &entry); err != nil {
		t.Fatal(err)
	}
	raw := string(entry.Observation)
	for _, mutate := range []func(string) string{
		func(s string) string { return strings.Replace(s, `"movement":1`, `"movement":null`, 1) },
		func(s string) string { return strings.Replace(s, `"health":1`, `"other":1`, 1) },
		func(s string) string {
			return strings.Replace(s, `"event_type":"unit.slept"`, `"event_type":"unit.woke"`, 1)
		},
		func(s string) string {
			return strings.Replace(s, `"player_id":"account-7"`, `"player_id":"foreign"`, 1)
		},
		func(s string) string {
			return strings.Replace(s, `"unit_id":"actor"`, `"unit_id":"actor","ignored_foreign":"CANARY"`, 1)
		},
		func(s string) string { return strings.Replace(s, `"own_before":`, `"complete":true,"own_before":`, 1) },
	} {
		if _, err := admitActorPhysicalBodyFact([]byte(mutate(raw)), "account-7", 0, 1); err == nil {
			t.Fatal("malformed/unbound physical history admitted")
		}
	}
}
