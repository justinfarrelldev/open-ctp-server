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
	"github.com/justinfarrelldev/open-ctp-server/internal/auth"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func TestSourceProductionQueuePostgresOwnerBaselinesReplayAndRollback(t *testing.T) {
	dsn := os.Getenv("GAMEPLAY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("select disposable TEMP-only PostgreSQL DSN")
	}
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			db, err := sqlx.Connect("postgres", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			db.SetMaxIdleConns(1)
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.Exec(query, args...); err != nil {
					t.Fatal(err)
				}
			}
			for _, ddl := range []string{
				`CREATE TEMP TABLE games(id BIGINT PRIMARY KEY,status TEXT,owner_account_id BIGINT,updated_at TIMESTAMPTZ,ended_at TIMESTAMPTZ,ended_by BIGINT,end_reason TEXT)`,
				`CREATE TEMP TABLE game_players(id BIGINT PRIMARY KEY,game_id BIGINT,account_id BIGINT,controller_kind TEXT)`,
				`CREATE TEMP TABLE world_snapshots(game_id BIGINT PRIMARY KEY,ruleset_canonical_json JSONB,ruleset_content_hash TEXT,ruleset_version TEXT)`,
				`CREATE TEMP TABLE world_turn_states(game_id BIGINT PRIMARY KEY,state_schema_version INT,revision BIGINT,last_event_sequence BIGINT,canonical_state_json JSONB,updated_at TIMESTAMPTZ)`,
				`CREATE TEMP TABLE gameplay_command_receipts(game_id BIGINT,actor_player_id BIGINT,idempotency_key TEXT,payload_sha256 TEXT,result_json JSONB,resulting_revision BIGINT,resulting_event_sequence BIGINT,PRIMARY KEY(game_id,actor_player_id,idempotency_key))`,
				`CREATE TEMP TABLE gameplay_events(game_id BIGINT,sequence BIGINT,revision BIGINT,ordinal INT,event_id TEXT,event_type TEXT,payload_json JSONB,PRIMARY KEY(game_id,sequence))`,
				`CREATE TEMP TABLE gameplay_event_outbox(game_id BIGINT,sequence BIGINT)`,
			} {
				exec(ddl)
			}
			state := productionQueueServiceState(t, mode)
			canonical, err := engine.CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			exec(`INSERT INTO games VALUES (44,'started',9,NOW())`)
			exec(`INSERT INTO game_players VALUES (7,44,9,'human'), (8,44,10,'human')`)
			exec(`INSERT INTO world_snapshots VALUES (44,$1::jsonb,$2,$3)`, string(state.Rules.Definitions), state.Rules.ContentHash, state.Rules.Version)
			exec(`INSERT INTO world_turn_states VALUES (44,1,0,0,$1::jsonb,NOW())`, string(canonical))
			read := func() engine.State {
				t.Helper()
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
			digest := func() []string {
				t.Helper()
				var values []string
				for _, table := range []string{"world_turn_states", "gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
					var value string
					if err := db.Get(&value, `SELECT COALESCE(jsonb_agg(to_jsonb(x))::text,'null') FROM (SELECT * FROM pg_temp.`+table+` ORDER BY 1,2) x`); err != nil {
						t.Fatal(err)
					}
					values = append(values, value)
				}
				return values
			}
			execute := func(account int, req CommandRequest) (Result, error) {
				current := read()
				sources := engine.Sources{Clock: fixedClock{time.Unix(100, 0).UTC()}, IDs: &fixedIDs{next: int(current.EventSequence)}, RNG: fixedRNG{}}
				session := &auth.Session{AccountID: account, ExpiresAt: time.Now().Add(time.Hour)}
				return New(store.New(db), sources).ExecuteCommand(context.Background(), session, req)
			}
			request := func(key, kind, payload string) CommandRequest {
				return CommandRequest{GameID: 44, ExpectedRevision: read().Revision, IdempotencyKey: key, CommandID: key, Type: kind, Payload: json.RawMessage(payload)}
			}
			accept := func(account int, req CommandRequest) Result {
				t.Helper()
				result, err := execute(account, req)
				if err != nil {
					t.Fatal(req.CommandID, err)
				}
				return result
			}
			accept(9, request("insert-coracle", engine.CommandEditProduction, `{"city_id":"home","entries":[{"item_id":"UNIT_CATAMARAN"},{"entry_id":"warrior"}]}`))
			if city := read().Cities[0]; city.StoredProduction != 75 || city.Queue[1].EntryID != "warrior" || city.ProductionBaseline != nil {
				t.Fatal("durable list insertion lost stock, identity or invented history", city)
			}
			end := engine.CommandRoundComplete
			if mode == "sequential" {
				end = engine.CommandPass
			}
			accept(9, request("end-first", end, `{}`))
			accept(10, request("end-second", end, `{}`))
			city := read().Cities[0]
			if city.ProductionBaseline == nil || city.ProductionBaseline.Stock != 100 {
				t.Fatal("ordinary owner begin did not durably record 100 shields", city)
			}
			change := request("change-building", engine.CommandEditProduction, `{"city_id":"home","operation":"change-current","queue_version":"ctp2-source-production-queue-v1","entries":[{"item_id":"BUILDING"},{"entry_id":"warrior"}]}`)
			exec(`ALTER TABLE pg_temp.gameplay_event_outbox ADD CONSTRAINT reject_queue CHECK (sequence < 0) NOT VALID`)
			before := digest()
			if _, err := execute(9, change); StatusCode(err) != 500 || !reflect.DeepEqual(before, digest()) {
				t.Fatal("late outbox failure did not roll back the command", err)
			}
			exec(`ALTER TABLE pg_temp.gameplay_event_outbox DROP CONSTRAINT reject_queue`)
			first := accept(9, change)
			if city := read().Cities[0]; city.StoredProduction != 75 || city.Queue[0].ID != "BUILDING" || city.ProductionBaseline.Stock != 100 {
				t.Fatal("valid replacement retry did not apply beginning category penalty", city)
			}
			if bytes.Contains(first.ViewerProjection, []byte(`"production_baseline"`)) {
				t.Fatal("private baseline leaked through receipt")
			}
			before = digest()
			replay := accept(9, change)
			if !reflect.DeepEqual(first, replay) || !reflect.DeepEqual(before, digest()) {
				t.Fatal("fresh service did not return exact durable receipt without writes")
			}
			stale := change
			stale.IdempotencyKey, stale.CommandID = "stale", "stale"
			if _, err := execute(9, stale); StatusCode(err) != 409 || !reflect.DeepEqual(before, digest()) {
				t.Fatal("stale replacement changed durable state", err)
			}
			if _, err := execute(11, request("outsider-clear", engine.CommandEditProduction, `{"city_id":"home","entries":[]}`)); StatusCode(err) != 403 || !reflect.DeepEqual(before, digest()) {
				t.Fatal("outsider changed durable state", err)
			}
			cancel := request("cancel-building", engine.CommandCancelProduction, `{"city_id":"home","item_id":"BUILDING"}`)
			ctx, stop := context.WithCancel(context.Background())
			clock := &productionQueueCancelClock{cancel: stop}
			canceled := New(store.New(db), engine.Sources{Clock: clock, IDs: &fixedIDs{}, RNG: fixedRNG{}})
			_, err = canceled.ExecuteCommand(ctx, testSession(), cancel)
			stop()
			if err == nil || clock.calls != 1 || !reflect.DeepEqual(before, digest()) {
				t.Fatal("post-trial cancellation left a durable command prefix", err, clock.calls)
			}
			accept(9, cancel)
			accept(9, request("restore-unit", engine.CommandEditProduction, `{"city_id":"home","operation":"change-current","queue_version":"ctp2-source-production-queue-v1","entries":[{"item_id":"UNIT_CATAMARAN"}]}`))
			accept(9, request("clear", engine.CommandEditProduction, `{"city_id":"home","entries":[]}`))
			if city := read().Cities[0]; city.StoredProduction != 100 || len(city.Queue) != 0 || city.ProductionBaseline.Stock != 100 {
				t.Fatal("cancel/clear altered stock or beginning history", city)
			}
			accept(9, request("rush-list", engine.CommandEditProduction, `{"city_id":"home","entries":[{"item_id":"UNIT_WARRIOR"},{"item_id":"UNIT_CATAMARAN"}]}`))
			accept(9, request("rush-front", engine.CommandRushBuy, `{"city_id":"home"}`))
			paid := read()
			if paid.Cities[0].PaidRush == nil || paid.Cities[0].StoredProduction != 100 || len(paid.Units) != 0 {
				t.Fatal("purchase was not a durable exact paid front", paid.Cities[0])
			}
			accept(9, request("end-rush-owner", end, `{}`))
			if mode == "sequential" || mode == "long_turn" {
				funded := read()
				if len(funded.Units) != 0 || funded.Cities[0].StoredProduction != 160 || funded.Cities[0].PaidRush == nil || funded.Cities[0].PaidRush.FundedProduction != 60 {
					t.Fatal("owner end did not durably fund the exact front without completing it", funded.Cities[0])
				}
			}
			accept(10, request("end-rush-other", end, `{}`))
			built := read()
			city = built.Cities[0]
			if len(built.Units) != 1 || built.Units[0].TypeID != "UNIT_WARRIOR" || city.PaidRush != nil || city.StoredProduction != 25 || city.ProductionBaseline == nil || city.ProductionBaseline.Stock != 25 || city.Queue[0].ID != "UNIT_CATAMARAN" {
				t.Fatal("next actual owner begin did not complete the funded head and record the remainder", city)
			}
		})
	}
}

type productionQueueCancelClock struct {
	calls  int
	cancel context.CancelFunc
}

func (c *productionQueueCancelClock) Now() time.Time {
	c.calls++
	c.cancel()
	return time.Unix(100, 0).UTC()
}

func productionQueueServiceState(t *testing.T, mode string) engine.State {
	t.Helper()
	policy, err := rules.CompileProductionQueuePolicy([]byte("CHANGE_CURRENTLY_BUILDING_ITEM_PENALTY 25\n"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.RuntimeRules{
		CompatibilityVersion: rules.CTP2CompatibilityVersion, ProductionTimingVersion: rules.OwnerProductionCadenceVersion,
		ManagementTimingVersion: rules.OriginalManagementTimingVersion, ProductionQueuePolicy: policy,
		Starter:  rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 100, Health: 10},
		Movement: rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}, Production: 25}}},
		Units: []rules.RuntimeUnitDefinition{{ID: "UNIT_WARRIOR", Domain: engine.DomainLand, Movement: 100, Health: 10, ProductionCost: 160},
			{ID: "UNIT_CATAMARAN", Domain: engine.DomainSea, Movement: 100, Health: 10, ProductionCost: 225}},
		Production: []rules.RuntimeProduction{{ID: "BUILDING", Kind: engine.ProductionBuilding, Cost: 300}},
	}
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := testState()
	state.Rules = engine.RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: definitions}
	state.Phase.Mode = mode
	state.Phase.ActivePlayerOrder = []string{"7", "8"}
	state.Players = append(state.Players, engine.Player{ID: "8", NationID: "nation-b", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman})
	state.Nations = []engine.Nation{{ID: "nation-a", Gold: 1000}, {ID: "nation-b"}}
	state.Tiles = []engine.Tile{{ID: "site", Terrain: engine.TerrainPlains, Open: true}}
	state.Cities = []engine.City{{ID: "home", OwnerID: "7", TileID: "site", Population: 1, StoredProduction: 75,
		Queue: []engine.ProductionItem{{EntryID: "warrior", ID: "UNIT_WARRIOR", Kind: engine.ProductionUnit, Cost: 160}}}}
	return state
}
