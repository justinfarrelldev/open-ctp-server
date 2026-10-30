package service

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func TestAcceptedProductionReplacementJSONBActorHistoryUsesActualEditIdentity(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for actual edit/JSONB/actor-history acceptance")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`); err != nil {
		t.Fatal(err)
	}
	state := replacementQueryState(t)
	state.Cities[0].StoredProduction = 6
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "ordinary-native-replacement", ActorPlayerID: "account-7", Type: engine.CommandEditProduction, Payload: json.RawMessage(`{"city_id":"own-city","entries":[{"item_id":"candidate"}]}`)}
	next, events, _, err := engine.Apply(state, command, state.Rules, engine.Sources{Clock: fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}, IDs: &fixedIDs{}, RNG: fixedRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	var own engine.City
	for _, city := range next.Cities {
		if city.ID == "own-city" {
			own = city
		}
	}
	if len(own.Queue) != 1 || own.StoredProduction != 0 {
		t.Fatal("ordinary replacement bypassed canonical queue/head-change authority")
	}
	raw, err := json.Marshal(events[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, next.EventSequence, next.Revision, string(raw)); err != nil {
		t.Fatal(err)
	}
	s := store.New(db)
	read := func() store.AIObservationWindowRow {
		t.Helper()
		rows, err := s.AIProductionWindow(ctx, 44, "account-7", next.EventSequence, next.EventSequence, state.EventSequence, -1, 1)
		if err != nil || len(rows) != 1 {
			t.Fatal("actual edit actor SQL query", err)
		}
		return rows[0]
	}
	row := read()
	scope := ai.ProductionHistoryPage{GameID: 44, PlayerID: "account-7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, From: ai.ProductionHistoryCursor{Sequence: state.EventSequence, ActorOrdinal: -1}}
	facts, done, err := admitProductionHistoryRow(row, scope, next.Phase.Turn, 1)
	if err != nil || !done || len(facts) != 1 || facts[0].Operation != "edit" || facts[0].CommandID != command.ID || facts[0].Position != 0 || facts[0].EntryID != own.Queue[0].EntryID || facts[0].Cost != 7 {
		t.Fatal("ordinary replacement -> event JSONB -> SQL -> strict operation admission lost actual identity", err)
	}
	original := append([]byte(nil), row.EntriesJSON...)
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,production}','[{"ordinal":500,"player_id":"foreign","operation":"edit","city_id":"FOREIGN_REPLACEMENT_CANARY"}]'::jsonb || (payload_json->'ai_observations'->'production'))`); err != nil {
		t.Fatal(err)
	}
	row = read()
	if !bytes.Equal(original, row.EntriesJSON) || bytes.Contains(row.EntriesJSON, []byte("CANARY")) {
		t.Fatal("foreign edit changed own operation/cursor/bytes")
	}
}
func TestProductionHistoryClosedOperationAndLegacyOmission(t *testing.T) {
	for _, operation := range []string{"", "edit", "future"} {
		raw := json.RawMessage(`{"turn":1,"player_id":"own","city_id":"city","command_id":"command","entry_id":"entry","item_id":"unit","item_kind":"unit","cost":7,"position":0}`)
		if operation != "" {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			fields["operation"], _ = json.Marshal(operation)
			raw, _ = json.Marshal(fields)
		}
		fact, err := admitActorProductionFact(raw, "own", 0, 1)
		if operation == "future" {
			if err == nil {
				t.Fatal("unknown edit/insertion semantics admitted")
			}
			continue
		}
		if err != nil || fact.Operation != operation {
			t.Fatal("legacy append/explicit edit operation lost", err)
		}
	}
}
