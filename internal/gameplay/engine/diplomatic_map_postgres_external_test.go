package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// Actual shared map BODY below private AI admission -> canonical JSONB ->
// production gateway projection. Sender-authorized Standard intelligence is
// legitimate; hidden city effects/HP/fuel/queue/terrain refresh are not.
// No autonomous policy/factory/CAS acceptance is claimed; the companion engine
// test verifies these unbound AI commands still fail public ApplyContext.
func TestDiplomaticMapActualPostgresGatewayStandardIntelAndNoPrivateRefresh(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("select disposable PostgreSQL")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, ddl := range []string{`CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`, `CREATE TEMP TABLE world_turn_states(game_id bigint PRIMARY KEY,state_schema_version integer,revision bigint,last_event_sequence bigint,canonical_state_json jsonb)`, `CREATE TEMP TABLE world_snapshots(game_id bigint PRIMARY KEY,ruleset_canonical_json jsonb,ruleset_content_hash text,ruleset_version text)`} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	s := engine.NativeMapSQLBodyFixture(t)
	r, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	tile := s.Tiles[0].ID
	d := r.Units[0]
	s.Units = []engine.Unit{{ID: "standard", TypeID: d.ID, OwnerID: "account-7", TileID: tile, Domain: d.Domain, Health: 77, MaxHealth: 99, Movement: 123, MaxFuel: 50, Fuel: 40}}
	if err := engine.NativePhysicalUnitAppended(&s, "standard"); err != nil {
		t.Fatal(err)
	}
	s.Cities = []engine.City{{ID: "public-city", Name: "public", OwnerID: "account-7", TileID: tile, Population: 3, Effects: []engine.Effect{{ID: "PRIVATE_CITY_CANARY", Kind: engine.EffectProtectFromNukes}}}}
	apply := func(actor, kind, body string) {
		t.Helper()
		next, events := engine.NativeMapSQLBody(t, s, actor, kind, body)
		s = next
		for _, event := range events {
			raw, _ := json.Marshal(event)
			if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, event.Sequence, s.Revision, string(raw)); err != nil {
				t.Fatal(err)
			}
		}
	}
	apply("account-7", engine.CommandEstablishContact, `{"target_player_id":"account-8"}`)
	apply("account-7", engine.CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"account-8","kind":"offer-map"}`)
	apply("account-8", engine.CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
	raw, err := engine.CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_turn_states VALUES(44,1,$1,$2,$3::jsonb)`, s.Revision, s.EventSequence, string(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3)`, string(s.Rules.Definitions), s.Rules.ContentHash, s.Rules.Version); err != nil {
		t.Fatal(err)
	}
	gateway := service.NewAIGateway(service.New(store.New(db), engine.Sources{}))
	in, err := gateway.ControllerInput(ctx, 44, "account-8")
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Projection.Units) != 1 || in.Projection.Units[0].MapIntelligence == nil || in.Projection.Units[0].Health != 0 || in.Projection.Units[0].Fuel != nil {
		t.Fatal("legitimate temporary unit intelligence lost or private fields leaked", in.Projection.Units)
	}
	encoded, _ := json.Marshal(in.Projection)
	if bytes.Contains(encoded, []byte("PRIVATE_CITY_CANARY")) {
		t.Fatal("map transferred private city effects")
	}
	if engine.MovementSight(s, "account-8", true)[tile] {
		t.Fatal("map created live terrain vision")
	}
	before := append([]byte{}, encoded...)
	s.Cities[0].Name = "HIDDEN_RENAME_CANARY"
	s.Cities[0].Population = 999
	s.Units[0].Health = 1
	s.Units[0].Fuel = 1
	raw, _ = engine.CanonicalStateJSON(s)
	if _, err := db.ExecContext(ctx, `UPDATE world_turn_states SET canonical_state_json=$1::jsonb`, string(raw)); err != nil {
		t.Fatal(err)
	}
	in, err = gateway.ControllerInput(ctx, 44, "account-8")
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(in.Projection)
	if !bytes.Equal(before, after) {
		t.Fatal("hidden city/private unit changes refreshed map recipient")
	}
}
