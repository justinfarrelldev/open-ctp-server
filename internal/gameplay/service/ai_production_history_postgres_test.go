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

func TestAcceptedProductionCommandJSONBActorHistoryAndCityFamilyIndependence(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for isolated accepted production/JSONB/history acceptance")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`); err != nil {
		t.Fatal(err)
	}
	state := controllerInputState(t)
	state.Tiles = []engine.Tile{{ID: "home", Terrain: engine.TerrainPlains, Open: true}}
	state.Cities = []engine.City{{ID: "owned", OwnerID: "account-7", TileID: "home", Population: 1, Happiness: 100}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "ordinary-production", ActorPlayerID: "account-7", Type: engine.CommandQueueProduction, Payload: json.RawMessage(`{"city_id":"owned","item":{"id":"unit","kind":"unit","cost":5}}`)}
	sources := engine.Sources{Clock: fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	next, events, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(events[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,1,$1,$2::jsonb)`, next.Revision, string(raw)); err != nil {
		t.Fatal(err)
	}
	s := store.New(db)
	rows, err := s.AIProductionWindow(ctx, 44, "account-7", 1, 1, 0, -1, 1)
	if err != nil || len(rows) != 1 || rows[0].ActorCount != 1 {
		t.Fatal("actual PostgreSQL queue projection failed", err)
	}
	scope := ai.ProductionHistoryPage{GameID: 44, PlayerID: "account-7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, From: ai.ProductionHistoryCursor{ActorOrdinal: -1}}
	facts, done, err := admitProductionHistoryRow(rows[0], scope, next.Phase.Turn, 1)
	if err != nil || !done || len(facts) != 1 || facts[0].EntryID != next.Cities[0].Queue[0].EntryID || facts[0].CommandID != command.ID || facts[0].Cost != 5 {
		t.Fatalf("ordinary production -> JSONB -> actor SQL -> strict queue admission %+v/%v", facts, err)
	}
	original := append([]byte(nil), rows[0].EntriesJSON...)
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,production}','[{"ordinal":99,"player_id":"foreign","city_id":"FOREIGN_QUEUE_CANARY","entry_id":"FOREIGN_ENTRY_CANARY"}]'::jsonb || (payload_json->'ai_observations'->'production'))`); err != nil {
		t.Fatal(err)
	}
	rows, err = s.AIProductionWindow(ctx, 44, "account-7", 1, 1, 0, -1, 1)
	if err != nil || len(rows) != 1 || !bytes.Equal(original, rows[0].EntriesJSON) || bytes.Contains(rows[0].EntriesJSON, []byte("CANARY")) {
		t.Fatal("foreign production count/order changed private actor bytes", err)
	}
	cityRows, err := s.AIObservationWindow(ctx, 44, "account-7", 1, 1, 0, -1, 1)
	if err != nil {
		t.Fatal(err)
	}
	cityScope := ai.CityHistoryPage{GameID: 44, PlayerID: "account-7", RulesHash: scope.RulesHash, CatalogHash: scope.CatalogHash, From: ai.CityHistoryCursor{ActorOrdinal: -1}}
	segment, err := admitCityHistoryRow(cityRows[0], cityScope, next.Phase.Turn, 1)
	if err != nil || !segment.ParentExhausted || len(segment.Facts) != 0 {
		t.Fatal("queue-only family poisoned settlement/city actor history", err)
	}
}
