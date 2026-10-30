package service

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"strings"
	"testing"
)

func rejectionHistoryEntry(ordinal int, actor, id string) string {
	return fmt.Sprintf(`{"actor_ordinal":%d,"observation":{"player_id":%q,"command_type":%q,"notification":{"id":%q,"player_id":%q,"kind":"order.rejected","turn":1,"command_id":%q}}}`, ordinal, actor, engine.CommandEditProduction, "order-rejected:"+strings.Repeat("a", 64), actor, id)
}
func TestActorRejectionHistoryBoundedContinuation(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	rows := cityHistoryRows()
	for seq := int64(1); seq <= 5; seq++ {
		count, entries := int64(0), `[]`
		if seq == 2 {
			count = 2
			entries = `[` + rejectionHistoryEntry(0, "account-7", "lost-old-result") + `,` + rejectionHistoryEntry(1, "account-7", "result-two") + `]`
		}
		values := cityHistoryRow(state, seq, count, entries)
		if count > 0 {
			values[5] = engine.AIRejectionObservationVersion
		}
		rows.AddRow(values...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WithArgs(int64(44), "account-7", int64(1), int64(5), 32, int64(0), -1, 2).WillReturnRows(rows)
	page, err := NewAIGateway(svc).RejectionObservationHistory(context.Background(), 44, "account-7", 5, ai.RejectionHistoryCursor{ActorOrdinal: -1}, 1)
	if err != nil || page.Complete || len(page.Rejections) != 1 || page.Rejections[0].Observation.Notification.CommandID != "lost-old-result" || page.Next != (ai.RejectionHistoryCursor{Sequence: 2, ActorOrdinal: 0}) {
		t.Fatalf("actual rejection prefix %+v/%v", page, err)
	}
	mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
	rows = cityHistoryRows()
	for seq := int64(2); seq <= 5; seq++ {
		count, entries := int64(0), `[]`
		if seq == 2 {
			count = 2
			entries = `[` + rejectionHistoryEntry(1, "account-7", "result-two") + `]`
		}
		values := cityHistoryRow(state, seq, count, entries)
		if count > 0 {
			values[5] = engine.AIRejectionObservationVersion
		}
		rows.AddRow(values...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(rows)
	next, err := NewAIGateway(svc).RejectionObservationHistory(context.Background(), 44, "account-7", 5, page.Next, 2)
	if err != nil || !next.Complete || len(next.Rejections) != 1 || next.Rejections[0].Observation.Notification.CommandID != "result-two" {
		t.Fatal("failure result skipped/replayed", err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestActorRejectionHistoryRequiresActiveSupportedOwnerAndFixedFrontier(t *testing.T) {
	for _, kind := range []string{"human", "legacy", "future", "terminal", "gap", "pin"} {
		t.Run(kind, func(t *testing.T) {
			svc, mock := newMockService(t)
			state := cityHistoryState(t)
			through := int64(5)
			switch kind {
			case "human":
				for n := range state.Players {
					if state.Players[n].ID == "account-7" {
						state.Players[n].Controller = engine.ControllerHuman
					}
				}
				state.AIControl.Players = state.AIControl.Players[1:]
			case "legacy":
				state.AIControl = nil
			case "future":
				through = 6
			case "terminal":
				state.Terminal = engine.TerminalState{Ended: true, Reason: "owner_ended", WinningPlayerID: "account-7"}
				state.Phase.ResolutionLocked = true
				state.AIControl.Players = nil
			}
			mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
			if kind == "gap" || kind == "pin" {
				rows := cityHistoryRows()
				for seq := int64(1); seq <= 5; seq++ {
					if kind == "gap" && seq == 1 {
						continue
					}
					count, entry := int64(0), `[]`
					if kind == "pin" && seq == 1 {
						count = 1
						entry = `[` + rejectionHistoryEntry(0, "account-7", "body") + `]`
					}
					values := cityHistoryRow(state, seq, count, entry)
					if count > 0 {
						values[5] = engine.AIRejectionObservationVersion
						values[7] = "foreign-rules"
					}
					rows.AddRow(values...)
				}
				mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(rows)
			}
			if _, err := NewAIGateway(svc).RejectionObservationHistory(context.Background(), 44, "account-7", through, ai.RejectionHistoryCursor{ActorOrdinal: -1}, 1); err == nil {
				t.Fatal("unproven failure authority exposed")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	svc, mock := newMockService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, ctx := range []context.Context{nil, ctx} {
		if _, err := NewAIGateway(svc).RejectionObservationHistory(ctx, 44, "account-7", 0, ai.RejectionHistoryCursor{ActorOrdinal: -1}, 1); err == nil {
			t.Fatal("invalid context reached authority")
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestActorRejectionStrictNestedAuthority(t *testing.T) {
	good := strings.TrimSuffix(strings.SplitN(rejectionHistoryEntry(0, "own", "body"), `"observation":`, 2)[1], "}")
	for _, kind := range []string{"owner", "nested-owner", "ordinal", "kind", "unknown", "null", "missing", "future", "identity", "amount", "type"} {
		t.Run(kind, func(t *testing.T) {
			raw := good
			switch kind {
			case "owner":
				raw = strings.Replace(raw, `"player_id":"own"`, `"player_id":"other"`, 1)
			case "nested-owner":
				raw = strings.ReplaceAll(raw, `"player_id":"own"`, `"player_id":"other"`)
			case "ordinal":
				raw = strings.Replace(raw, `{"player_id"`, `{"ordinal":91,"player_id"`, 1)
			case "kind":
				raw = strings.Replace(raw, "order.rejected", "production.completed", 1)
			case "unknown":
				raw = strings.Replace(raw, `"notification":{`, `"notification":{"private":true,`, 1)
			case "null":
				raw = strings.Replace(raw, `"command_id":"body"`, `"command_id":null`, 1)
			case "missing":
				raw = strings.Replace(raw, `,"command_id":"body"`, "", 1)
			case "future":
				raw = strings.Replace(raw, `"turn":1`, `"turn":10`, 1)
			case "identity":
				raw = strings.Replace(raw, "order-rejected:", "invented:", 1)
			case "amount":
				raw = strings.Replace(raw, `"notification":{`, `"notification":{"amount":1,`, 1)
			case "type":
				raw = strings.Replace(raw, engine.CommandEditProduction, "invented.body", 1)
			}
			if _, err := admitActorRejectionFact([]byte(raw), "own", 0, 2); err == nil {
				t.Fatal("unproven nested authority admitted")
			}
		})
	}
	if _, err := admitActorRejectionFact([]byte(good), "own", 0, 2); err != nil {
		t.Fatal("valid authority rejected", err)
	}
}
