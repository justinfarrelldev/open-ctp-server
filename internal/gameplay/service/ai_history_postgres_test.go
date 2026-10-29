package service

import (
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

func TestOwnedCityCommandJSONBHistoryProjectionAndAdmission(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for isolated command/JSONB/history acceptance")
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
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE gameplay_events(game_id bigint, sequence bigint, revision bigint, payload_json jsonb, PRIMARY KEY(game_id,sequence))`); err != nil {
		t.Fatal(err)
	}
	state := controllerInputState(t)
	state.Tiles = []engine.Tile{{ID: "home", Terrain: engine.TerrainPlains, Open: true}}
	state.Units = []engine.Unit{{ID: "settler", OwnerID: "account-7", TileID: "home", Domain: engine.DomainLand, Health: 10, MaxHealth: 10, Movement: 1, Effects: []engine.Effect{{ID: "settler", Kind: engine.EffectSettler}}}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "ordinary-found", ActorPlayerID: "account-7", Type: engine.CommandFoundCity, Payload: json.RawMessage(`{"unit_id":"settler","city_id":"owned","name":"Owned"}`)}
	sources := engine.Sources{Clock: fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	next, events, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(events[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,1,1,$1::jsonb)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	rows, err := store.New(db).AIObservationWindow(ctx, 44, "account-7", 1, 1, 0, -1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateCityHistoryWindow(rows, 1, 1, next.Revision); err != nil {
		t.Fatal(err)
	}
	scope := ai.CityHistoryPage{GameID: 44, PlayerID: "account-7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, From: ai.CityHistoryCursor{ActorOrdinal: -1}}
	segment, err := admitCityHistoryRow(rows[0], scope, next.Phase.Turn, 1)
	if err != nil || !segment.ParentExhausted || len(segment.Facts) != 1 || segment.Facts[0].CityID != "owned" || segment.Facts[0].Ordinal != 0 || !segment.Facts[0].PositionKnown {
		t.Fatalf("ordinary engine -> actual JSONB -> actor SQL -> private admission=%+v %v", segment, err)
	}
}
