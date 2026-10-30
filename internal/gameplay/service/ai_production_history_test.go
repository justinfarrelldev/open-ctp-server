package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func productionHistoryEntry(ordinal int, actor, id string) string {
	return fmt.Sprintf(`{"actor_ordinal":%d,"observation":{"turn":1,"player_id":%q,"city_id":"city","command_id":"queue-command","entry_id":%q,"item_id":"U0","item_kind":"unit","cost":5,"position":0}}`, ordinal, actor, id)
}
func TestActorProductionHistoryBoundedContinuationAndStrictInsertionScope(t *testing.T) {
	ctx := context.Background()
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	from := ai.ProductionHistoryCursor{ActorOrdinal: -1}
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	rows := cityHistoryRows()
	for sequence := int64(1); sequence <= 5; sequence++ {
		count, entry := int64(0), `[]`
		if sequence == 2 {
			count = 2
			entry = `[` + productionHistoryEntry(0, "account-7", "entry-1") + `,` + productionHistoryEntry(1, "account-7", "entry-2") + `]`
		}
		values := cityHistoryRow(state, sequence, count, entry)
		if count > 0 {
			values[5] = engine.AIProductionObservationVersion
		}
		rows.AddRow(values...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WithArgs(int64(44), "account-7", int64(1), int64(5), 32, int64(0), -1, 2).WillReturnRows(rows)
	page, err := NewAIGateway(svc).ProductionObservationHistory(ctx, 44, "account-7", 5, from, 1)
	if err != nil || page.Complete || len(page.Production) != 1 || page.Production[0].Observation.EntryID != "entry-1" || page.Next.Sequence != 2 || page.Next.ActorOrdinal != 0 || page.Schema != ai.ProductionHistoryPageVersion {
		t.Fatalf("private production prefix %+v/%v", page, err)
	}
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	rows = cityHistoryRows()
	for sequence := int64(2); sequence <= 5; sequence++ {
		count, entry := int64(0), `[]`
		if sequence == 2 {
			count = 2
			entry = `[` + productionHistoryEntry(1, "account-7", "entry-2") + `]`
		}
		values := cityHistoryRow(state, sequence, count, entry)
		if count > 0 {
			values[5] = engine.AIProductionObservationVersion
		}
		rows.AddRow(values...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(rows)
	next, err := NewAIGateway(svc).ProductionObservationHistory(ctx, 44, "account-7", 5, page.Next, 2)
	if err != nil || !next.Complete || len(next.Production) != 1 || next.Production[0].Observation.EntryID != "entry-2" || next.Next.ActorOrdinal != -1 {
		t.Fatal("fixed production frontier skipped/replayed queue insertion", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestActorProductionHistoryRequiresActiveNativeActorFrontierAndContext(t *testing.T) {
	for _, kind := range []string{"human", "legacy", "future", "terminal"} {
		t.Run(kind, func(t *testing.T) {
			svc, mock := newMockService(t)
			state := cityHistoryState(t)
			through := int64(5)
			switch kind {
			case "human":
				for i := range state.Players {
					if state.Players[i].ID == "account-7" {
						state.Players[i].Controller = engine.ControllerHuman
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
			if _, err := NewAIGateway(svc).ProductionObservationHistory(context.Background(), 44, "account-7", through, ai.ProductionHistoryCursor{ActorOrdinal: -1}, 1); err == nil {
				t.Fatal("production facts exposed without active supported actor/frontier")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	svc, mock := newMockService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewAIGateway(svc).ProductionObservationHistory(ctx, 44, "account-7", 0, ai.ProductionHistoryCursor{ActorOrdinal: -1}, 1); err == nil {
		t.Fatal("canceled production history reached authority")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestActorProductionHistoryRejectsForeignGlobalOrIncompleteAcceptedEvidence(t *testing.T) {
	for _, kind := range []string{"foreign", "global-ordinal", "missing-entry", "negative-cost", "wrong-schema", "gap"} {
		t.Run(kind, func(t *testing.T) {
			svc, mock := newMockService(t)
			state := cityHistoryState(t)
			mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
			rows := cityHistoryRows()
			for sequence := int64(1); sequence <= 5; sequence++ {
				if kind == "gap" && sequence == 1 {
					continue
				}
				count, entry := int64(0), `[]`
				if sequence == 1 {
					count = 1
					entry = productionHistoryEntry(0, "account-7", "entry-1")
					switch kind {
					case "foreign":
						entry = productionHistoryEntry(0, "account-8", "entry-1")
					case "global-ordinal":
						entry = `{"actor_ordinal":0,"observation":{"ordinal":99,"turn":1,"player_id":"account-7","city_id":"city","command_id":"queue","entry_id":"entry","item_id":"U0","item_kind":"unit","cost":5,"position":0}}`
					case "missing-entry":
						entry = `{"actor_ordinal":0,"observation":{"turn":1,"player_id":"account-7","city_id":"city","command_id":"queue","item_id":"U0","item_kind":"unit","cost":5,"position":0}}`
					case "negative-cost":
						entry = `{"actor_ordinal":0,"observation":{"turn":1,"player_id":"account-7","city_id":"city","command_id":"queue","entry_id":"entry","item_id":"U0","item_kind":"unit","cost":-1,"position":0}}`
					}
					entry = `[` + entry + `]`
				}
				values := cityHistoryRow(state, sequence, count, entry)
				if count > 0 && kind != "wrong-schema" {
					values[5] = engine.AIProductionObservationVersion
				}
				rows.AddRow(values...)
			}
			mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(rows)
			page, err := NewAIGateway(svc).ProductionObservationHistory(context.Background(), 44, "account-7", 5, ai.ProductionHistoryCursor{ActorOrdinal: -1}, 4)
			if err == nil || len(page.Production) > 0 {
				t.Fatal("malformed/foreign/unproven queue insertion crossed actor history")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
