package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

type retainedOrderReplayIDs struct{}

func (retainedOrderReplayIDs) Next() string { panic("receipt replay reached ordinary ID source") }

type retainedOrderReplayRNG struct{}

func (retainedOrderReplayRNG) Next(string, uint64) (uint64, uint64) {
	panic("receipt replay reached ordinary RNG")
}

// Synthetic legacy request acceptance, not original native birth/work-CAS or a
// terminal whole-game fixture. Every authority read uses actual TEMP PostgreSQL.
func TestRetainedOrderFogActualPostgresFourModesRestartReplayAndFullReference(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			dsn := os.Getenv("GAMEPLAY_POSTGRES_DSN")
			if dsn == "" {
				t.Skip("select disposable TEMP-only PostgreSQL DSN")
			}
			db, err := sqlx.Connect("postgres", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			db.SetMaxIdleConns(1)
			ctx := context.Background()
			for _, ddl := range []string{
				`CREATE TEMP TABLE games(id BIGINT PRIMARY KEY,status TEXT,owner_account_id BIGINT,updated_at TIMESTAMPTZ)`,
				`CREATE TEMP TABLE game_players(id BIGINT PRIMARY KEY,game_id BIGINT,account_id BIGINT,controller_kind TEXT)`,
				`CREATE TEMP TABLE world_snapshots(game_id BIGINT PRIMARY KEY,ruleset_canonical_json JSONB,ruleset_content_hash TEXT,ruleset_version TEXT)`,
				`CREATE TEMP TABLE world_turn_states(game_id BIGINT PRIMARY KEY,state_schema_version INT,revision BIGINT,last_event_sequence BIGINT,canonical_state_json JSONB,updated_at TIMESTAMPTZ)`,
				`CREATE TEMP TABLE gameplay_command_receipts(game_id BIGINT,actor_player_id BIGINT,idempotency_key TEXT,payload_sha256 TEXT,result_json JSONB,resulting_revision BIGINT,resulting_event_sequence BIGINT,PRIMARY KEY(game_id,actor_player_id,idempotency_key))`,
				`CREATE TEMP TABLE gameplay_events(game_id BIGINT,sequence BIGINT,revision BIGINT,ordinal INT,event_id TEXT,event_type TEXT,payload_json JSONB,PRIMARY KEY(game_id,sequence))`,
				`CREATE TEMP TABLE gameplay_event_outbox(game_id BIGINT,sequence BIGINT)`,
			} {
				if _, err := db.Exec(ddl); err != nil {
					t.Fatal(err)
				}
			}
			runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 100, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "walker", Domain: engine.DomainLand, Movement: 100, Health: 10}}, Production: []rules.RuntimeProduction{{ID: "walker", Kind: engine.ProductionUnit}}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}}}}}
			defs, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
			if err != nil {
				t.Fatal(err)
			}
			state := testState()
			state.Rules = engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: defs}
			state.Topology = &topology.Grid{Shape: topology.Flat, Width: 100, Height: 98}
			state.Phase.Mode = mode
			state.Phase.ActivePlayerOrder = []string{"7", "8"}
			state.Players = append(state.Players, engine.Player{ID: "8", NationID: "nation-b", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman})
			state.Nations = []engine.Nation{{ID: "nation-a"}, {ID: "nation-b"}}
			spent := false
			state.Units = []engine.Unit{{ID: "walker", TypeID: "walker", OwnerID: "7", TileID: "0,0", Domain: engine.DomainLand, Movement: 0, MaxMovement: 100, FirstMove: &spent, Health: 10, MaxHealth: 10, VisibilityRange: 2}}
			for y := 0; y < 98; y++ {
				for x := 0; x < 100; x++ {
					state.Tiles = append(state.Tiles, engine.Tile{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Terrain: engine.TerrainPlains, Open: true})
				}
			}
			raw, err := engine.CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			for _, q := range []string{`INSERT INTO games VALUES(44,'started',9,NOW())`, `INSERT INTO game_players VALUES(7,44,9,'human'),(8,44,10,'human')`} {
				if _, err := db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.Exec(`INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3)`, string(defs), hash, state.Rules.Version); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO world_turn_states VALUES(44,1,0,0,$1::jsonb,NOW())`, string(raw)); err != nil {
				t.Fatal(err)
			}
			read := func() engine.State {
				row, err := store.New(db).ReadAggregate(44)
				if err != nil {
					t.Fatal(err)
				}
				s, err := engine.DecodeCanonicalStateJSON(row.CanonicalStateJSON)
				if err != nil {
					t.Fatal(err)
				}
				return s
			}
			digest := func() string {
				var values []string
				for _, table := range []string{"world_turn_states", "gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
					var v string
					query := `SELECT COALESCE(jsonb_agg(to_jsonb(x))::text,'null') FROM(SELECT * FROM pg_temp.` + table + ` ORDER BY 1,2) x`
					if err := db.Get(&v, query); err != nil {
						t.Fatal(err)
					}
					values = append(values, v)
				}
				return strings.Join(values, "\n")
			}
			for index, kind := range []string{engine.CommandSetMovementOrder, engine.CommandCancelMovementOrder} {
				loaded := read()
				before, err := visibility.Update(loaded)
				if err != nil {
					t.Fatal(err)
				}
				key := fmt.Sprint("order-fog-", index)
				payload := json.RawMessage(`{"unit_id":"walker","target_x":4,"target_y":0}`)
				if kind == engine.CommandCancelMovementOrder {
					payload = []byte(`{"unit_id":"walker"}`)
				}
				req := CommandRequest{GameID: 44, ExpectedRevision: loaded.Revision, IdempotencyKey: key, CommandID: key, Type: kind, Payload: payload}
				sources := func() engine.Sources {
					return engine.Sources{Clock: fixedClock{time.Unix(100, 0).UTC()}, IDs: &fixedIDs{next: int(loaded.EventSequence)}, RNG: fixedRNG{}}
				}
				expected, events, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: key, IdempotencyKey: key, ActorPlayerID: "7", Type: kind, Payload: payload}, before.Rules, sources())
				if err != nil {
					t.Fatal(err)
				}
				expected, err = visibility.Update(expected)
				if err != nil {
					t.Fatal(err)
				}
				// Fresh service/store construction on every actual command and replay.
				got, err := New(store.New(db), sources()).ExecuteCommand(ctx, testSession(), req)
				if err != nil {
					t.Fatal(err)
				}
				actual := read()
				wantJSON, err := engine.CanonicalStateJSON(expected)
				if err != nil {
					t.Fatal(err)
				}
				// The unchanged legacy JSONB codec reorders raw queued envelopes.
				// Apply that SAME physical SQL codec to the full-update reference;
				// don't claim uninterrupted legacy raw-byte identity across JSONB.
				var referenceSQL []byte
				if err := db.Get(&referenceSQL, `SELECT $1::jsonb`, string(wantJSON)); err != nil {
					t.Fatal(err)
				}
				referenceState, err := engine.DecodeCanonicalStateJSON(referenceSQL)
				if err != nil {
					t.Fatal(err)
				}
				wantJSON, err = engine.CanonicalStateJSON(referenceState)
				if err != nil {
					t.Fatal(err)
				}
				gotJSON, err := engine.CanonicalStateJSON(actual)
				if err != nil || string(wantJSON) != string(gotJSON) {
					for n := 0; n < len(wantJSON) && n < len(gotJSON); n++ {
						if wantJSON[n] != gotJSON[n] {
							t.Logf("first differing canonical bytes expected=%s actual=%s", wantJSON[max(0, n-60):min(len(wantJSON), n+200)], gotJSON[max(0, n-60):min(len(gotJSON), n+200)])
							break
						}
					}
					t.Fatal("durable full-update reference differs", mode, kind, err)
				}
				var stored []struct {
					Payload json.RawMessage `db:"payload_json"`
				}
				if err := db.Select(&stored, `SELECT payload_json FROM gameplay_events WHERE sequence>$1 ORDER BY sequence`, loaded.EventSequence); err != nil {
					t.Fatal(err)
				}
				var actualEvents []engine.Event
				for _, row := range stored {
					var event engine.Event
					if err := json.Unmarshal(row.Payload, &event); err != nil {
						t.Fatal(err)
					}
					actualEvents = append(actualEvents, event)
				}
				wantEvents, e := engine.CanonicalEventsJSON(events)
				gotEvents, ge := engine.CanonicalEventsJSON(actualEvents)
				if e != nil || ge != nil || string(wantEvents) != string(gotEvents) {
					t.Fatal("durable event order/RNG reference differs", e, ge)
				}
				var projection visibility.Projection
				if err := json.Unmarshal(got.ViewerProjection, &projection); err != nil {
					t.Fatal(err)
				}
				fullProjection, err := visibility.Project(expected, "7")
				if err != nil {
					t.Fatal(err)
				}
				fullJSON, err := json.Marshal(fullProjection)
				if err != nil {
					t.Fatal(err)
				}
				var fullValue, actualValue any
				if json.Unmarshal(fullJSON, &fullValue) != nil || json.Unmarshal(got.ViewerProjection, &actualValue) != nil || !reflect.DeepEqual(fullValue, actualValue) {
					t.Fatal("fresh complete response projection differs from full-update reference")
				}
				if mode == "sequential" || mode == "long_turn" {
					wantedOrders := 0
					if index == 0 {
						wantedOrders = 1
					}
					if len(actual.MovementOrders) != wantedOrders {
						t.Fatal("actual immediate intent body was not exercised", kind, len(actual.MovementOrders))
					}
				}
				if len(projection.MovementOrders) != len(actual.MovementOrders) {
					t.Fatal("full response used stale retained intent")
				}
				other, err := visibility.Project(actual, "8")
				if err != nil || len(other.MovementOrders) != 0 {
					t.Fatal("foreign journey disclosed", err)
				}
				checkpoint := digest()
				replaySources := sources()
				replaySources.IDs = retainedOrderReplayIDs{}
				replaySources.RNG = retainedOrderReplayRNG{}
				replay, err := New(store.New(db), replaySources).ExecuteCommand(ctx, testSession(), req)
				if err != nil || replay.Revision != got.Revision || replay.EventCursor != got.EventCursor || digest() != checkpoint {
					t.Fatal("restart receipt replay wrote authority/events/outbox", err)
				}
				var a, b any
				if json.Unmarshal(got.Receipt, &a) != nil || json.Unmarshal(replay.Receipt, &b) != nil || !reflect.DeepEqual(a, b) {
					t.Fatal("legacy receipt semantic replay changed")
				}
			}
		})
	}
}
