package service

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// Actual ordinary bodies -> TEMP JSONB -> real actor-before-number window and
// real gateway admission. One connection; no persistent user/game table writes.
func TestActualPhysicalBodyHistoryPostgresGatewayFixedFrontierAndForeignCanary(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for TEMP-only actual physical body history")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, ddl := range []string{`CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`, `CREATE TEMP TABLE world_turn_states(game_id bigint PRIMARY KEY,state_schema_version int,revision bigint,last_event_sequence bigint,canonical_state_json jsonb)`, `CREATE TEMP TABLE world_snapshots(game_id bigint PRIMARY KEY,ruleset_canonical_json jsonb,ruleset_content_hash text,ruleset_version text)`} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	state := controllerInputState(t)
	rt := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "actor-type", Domain: engine.DomainLand, Movement: 1, Health: 1}}, Production: []rules.RuntimeProduction{{ID: "actor-type", Kind: "unit", Cost: 1}}}
	definition, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = definition
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state.AIControl.Players = nil
	state.Revision = 0
	state.EventSequence = 0
	state.Nations = []engine.Nation{{ID: state.Players[0].NationID}, {ID: state.Players[1].NationID}}
	state.Tiles = []engine.Tile{{ID: "home", Terrain: engine.TerrainPlains, Open: true}}
	state.Units = []engine.Unit{{ID: "actor", TypeID: "actor-type", OwnerID: "account-7", TileID: "home", Domain: engine.DomainLand, Health: 1, MaxHealth: 1, Movement: 1, MaxMovement: 1}}
	state, err = engine.InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.InitializeAIPhysicalBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	for _, kind := range []string{engine.CommandSleep, engine.CommandWake, engine.CommandDisband} {
		next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: kind, ActorPlayerID: "account-7", Type: kind, Payload: []byte(`{"unit_id":"actor","ignored":"PRIVATE_RAW_BODY_CANARY"}`)}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		state = next
		for _, event := range events {
			raw, _ := json.Marshal(event)
			if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, event.Sequence, state.Revision, string(raw)); err != nil {
				t.Fatal(err)
			}
		}
	}
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_turn_states VALUES(44,1,$1,$2,$3::jsonb)`, state.Revision, state.EventSequence, string(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3)`, string(state.Rules.Definitions), state.Rules.ContentHash, state.Rules.Version); err != nil {
		t.Fatal(err)
	}
	gateway := NewAIGateway(New(store.New(db), sources))
	page, err := gateway.PhysicalBodyObservationHistory(ctx, 44, "account-7", 3, ai.PhysicalBodyHistoryCursor{ActorOrdinal: -1}, 1)
	if err != nil || page.Complete || len(page.Bodies) != 1 || page.Bodies[0].Observation.CommandID != engine.CommandSleep {
		t.Fatal("real gateway body prefix lost", page, err)
	}
	first, _ := json.Marshal(page)
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,physical_bodies}','[{"ordinal":999,"player_id":"foreign","FOREIGN_PRIVATE_CANARY":{"roster":9000}}]'::jsonb || (payload_json->'ai_observations'->'physical_bodies'))`); err != nil {
		t.Fatal(err)
	}
	changed, err := gateway.PhysicalBodyObservationHistory(ctx, 44, "account-7", 3, ai.PhysicalBodyHistoryCursor{ActorOrdinal: -1}, 1)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := json.Marshal(changed)
	if !bytes.Equal(first, second) || bytes.Contains(second, []byte("CANARY")) {
		t.Fatal("foreign/raw private payload changed own body page")
	}
	tail, err := gateway.PhysicalBodyObservationHistory(ctx, 44, "account-7", 3, page.Next, 128)
	if err != nil || !tail.Complete || len(tail.Bodies) != 2 || tail.Bodies[0].Observation.CommandID != engine.CommandWake || !reflect.DeepEqual(tail.Bodies[1].Observation.RemovedOwnUnitIDs, []string{"actor"}) {
		t.Fatal("actual old/new own bodies lost on continuation", tail, err)
	}
}
