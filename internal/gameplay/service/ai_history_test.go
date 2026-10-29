package service

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const cityHistoryQueryPattern = `WITH parent_window AS \(`

func cityHistoryRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"sequence", "revision", "event_sequence", "batch_kind", "cities_kind", "schema", "game_id", "rules_hash", "catalog_hash", "recipients_valid", "actor_count", "entries_json"})
}
func cityHistoryRow(state engine.State, sequence, count int64, entries string) []driver.Value {
	kind, cities, schema, game, rules, catalog := "", "", "", "", "", ""
	if count > 0 {
		kind = "object"
		cities = "array"
		schema = engine.AIObservationVersion
		game = "44"
		rules = state.Rules.ContentHash
		catalog = state.AIControl.CatalogHash
	}
	return []driver.Value{sequence, sequence, fmt.Sprint(sequence), kind, cities, schema, game, rules, catalog, true, count, entries}
}
func cityHistoryEntry(ordinal int, cityID, actor string) string {
	return fmt.Sprintf(`{"actor_ordinal":%d,"observation":{"turn":1,"kind":"city-created","player_id":%q,"city_id":%q,"tile_id":"home","position_known":true,"x":0,"y":0,"population":1}}`, ordinal, actor, cityID)
}
func cityHistoryState(t *testing.T) engine.State {
	state := controllerInputState(t)
	state.Revision = 5
	state.EventSequence = 5
	return state
}
func TestActorCityHistoryBoundedPartialParentAndFixedFrontier(t *testing.T) {
	svc, mock := newMockService(t)
	state := cityHistoryState(t)
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	rows := cityHistoryRows()
	rows.AddRow(cityHistoryRow(state, 1, 0, `[]`)...)
	rows.AddRow(cityHistoryRow(state, 2, 3, `[`+cityHistoryEntry(0, "first", "account-7")+`,`+cityHistoryEntry(1, "second", "account-7")+`]`)...)
	for sequence := int64(3); sequence <= 5; sequence++ {
		rows.AddRow(cityHistoryRow(state, sequence, 0, `[]`)...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WithArgs(int64(44), "account-7", int64(1), int64(5), 32, int64(0), -1, 2).WillReturnRows(rows)
	from := ai.CityHistoryCursor{ActorOrdinal: -1}
	page, err := NewAIGateway(svc).CityObservationHistory(context.Background(), 44, "account-7", 5, from, 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Complete || len(page.Cities) != 1 || page.Next.Sequence != 2 || page.Next.ActorOrdinal != 0 || page.Cities[0].Observation.Ordinal != 0 || page.Cities[0].Observation.CityID != "first" || page.Schema != ai.CityHistoryPageVersion || page.ThroughSequence != 5 {
		t.Fatalf("partial parent=%+v", page)
	}
	mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
	rows = cityHistoryRows()
	rows.AddRow(cityHistoryRow(state, 2, 3, `[`+cityHistoryEntry(1, "second", "account-7")+`,`+cityHistoryEntry(2, "third", "account-7")+`]`)...)
	for sequence := int64(3); sequence <= 5; sequence++ {
		rows.AddRow(cityHistoryRow(state, sequence, 0, `[]`)...)
	}
	mock.ExpectQuery(cityHistoryQueryPattern).WithArgs(int64(44), "account-7", int64(2), int64(5), 32, int64(2), 0, 3).WillReturnRows(rows)
	next, err := NewAIGateway(svc).CityObservationHistory(context.Background(), 44, "account-7", 5, page.Next, 2)
	if err != nil || !next.Complete || next.Next.Sequence != 5 || next.Next.ActorOrdinal != -1 || len(next.Cities) != 2 || next.Cities[0].Observation.CityID != "second" {
		t.Fatalf("continued page=%+v %v", next, err)
	}
	raw, _ := json.Marshal(next)
	if string(raw) == "" {
		t.Fatal("history DTO encoding failed")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestActorCityHistoryGapAndForeignOrMismatchedFactsFailClosed(t *testing.T) {
	for _, kind := range []string{"gap", "truncated", "foreign", "wrong-game", "cursor", "missing-recipient"} {
		t.Run(kind, func(t *testing.T) {
			svc, mock := newMockService(t)
			state := cityHistoryState(t)
			mock.ExpectQuery(privateReadAggregatePattern).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, state))
			rows := cityHistoryRows()
			from := ai.CityHistoryCursor{ActorOrdinal: -1}
			switch kind {
			case "gap":
				rows.AddRow(cityHistoryRow(state, 2, 0, `[]`)...)
			case "truncated":
				rows.AddRow(cityHistoryRow(state, 1, 0, `[]`)...)
			case "foreign", "wrong-game", "cursor", "missing-recipient":
				for sequence := int64(1); sequence <= 5; sequence++ {
					entry, count := `[]`, int64(0)
					if sequence == 1 {
						actor := "account-7"
						if kind == "foreign" {
							actor = "account-8"
						}
						entry = `[` + cityHistoryEntry(0, "private", actor) + `]`
						count = 1
					}
					values := cityHistoryRow(state, sequence, count, entry)
					if sequence == 1 && kind == "wrong-game" {
						values[6] = "45"
					}
					if sequence == 1 && kind == "missing-recipient" {
						values[9] = false
					}
					rows.AddRow(values...)
				}
				if kind == "cursor" {
					from = ai.CityHistoryCursor{Sequence: 1, ActorOrdinal: 3}
				}
			}
			mock.ExpectQuery(cityHistoryQueryPattern).WillReturnRows(rows)
			page, err := NewAIGateway(svc).CityObservationHistory(context.Background(), 44, "account-7", 5, from, 2)
			if err == nil || len(page.Cities) > 0 {
				t.Fatal("incomplete/foreign/malformed private history exposed")
			}
			if kind == "gap" || kind == "truncated" {
				if !errors.Is(err, ai.ErrCityHistoryGap) {
					t.Fatalf("missing history not explicit: %v", err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestActorCityHistoryRejectsHumanLegacyFutureAndCancellation(t *testing.T) {
	for _, kind := range []string{"human", "legacy", "future", "terminal"} {
		t.Run(kind, func(t *testing.T) {
			svc, mock := newMockService(t)
			state := cityHistoryState(t)
			switch kind {
			case "human":
				state.Players[0].Controller = engine.ControllerHuman
				state.AIControl.Players = state.AIControl.Players[1:]
			case "legacy":
				state.AIControl = nil
			case "terminal":
				state.Terminal = engine.TerminalState{Ended: true, Reason: "owner_ended", WinningPlayerID: "account-7"}
				state.Phase.ResolutionLocked = true
				state.AIControl.Players = nil
			}
			mock.ExpectQuery(privateReadAggregatePattern).WillReturnRows(aggregateRows(t, state))
			through := int64(5)
			if kind == "future" {
				through = 6
			}
			if _, err := NewAIGateway(svc).CityObservationHistory(context.Background(), 44, "account-7", through, ai.CityHistoryCursor{ActorOrdinal: -1}, 2); err == nil {
				t.Fatal("unauthorized/unsupported/future actor history accepted")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	svc, mock := newMockService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewAIGateway(svc).CityObservationHistory(ctx, 44, "account-7", 5, ai.CityHistoryCursor{ActorOrdinal: -1}, 2); !errors.Is(err, context.Canceled) {
		t.Fatal("pre-canceled history read ignored")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
