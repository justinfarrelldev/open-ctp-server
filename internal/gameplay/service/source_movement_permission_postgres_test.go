package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// Real selected retail movement masks through ordinary membership/CAS/body/SQL,
// NOT a native source-year/AI-factory or source birth fixture.
func TestImportedCoracleLongshipActualPostgresFourModesRollbackRestartAndReplay(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("select disposable TEMP-only PostgreSQL")
	}
	directory := filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata")
	if installation := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"); installation != "" {
		directory = filepath.Join(installation, "ctp2_data", "default", "gamedata")
	}
	retail, err := rules.LoadRetailRulesFromDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.ProjectRetailRuntime(retail)
	defs, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := rules.CompileRuntime(defs, hash)
	if err != nil {
		t.Fatal(err)
	}
	shallow, deep := "", ""
	for _, cell := range compiled.NativeConnectivity.Terrains {
		if cell.Movement&rules.NativeMoveShallowWater != 0 {
			shallow = cell.ID
		}
		if cell.Movement&rules.NativeMoveSea != 0 && cell.Movement&rules.NativeMoveShallowWater == 0 {
			deep = cell.ID
		}
	}
	if shallow == "" || deep == "" {
		t.Fatal("actual source water types missing")
	}
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, kind := range []string{"UNIT_CATAMARAN", "UNIT_LONGSHIP"} {
			t.Run(mode+"/"+kind, func(t *testing.T) {
				db, err := sqlx.Connect("postgres", dsn)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				db.SetMaxOpenConns(1)
				db.SetMaxIdleConns(1)
				for _, ddl := range []string{
					`CREATE TEMP TABLE games(id BIGINT PRIMARY KEY,status TEXT,owner_account_id BIGINT,updated_at TIMESTAMPTZ,ended_at TIMESTAMPTZ,ended_by BIGINT,end_reason TEXT)`,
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
				s := testState()
				s.Rules = engine.RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: defs}
				s.Phase.Mode = mode
				s.Phase.ActivePlayerOrder = []string{"7", "8"}
				s.Topology = &topology.Grid{Shape: topology.Flat, Width: 2, Height: 2}
				s.Players = append(s.Players, engine.Player{ID: "8", NationID: "nation-b", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman})
				s.Nations = []engine.Nation{{ID: "nation-a", Gold: 1000}, {ID: "nation-b", Gold: 1000}}
				d, known := compiled.Unit(kind)
				if !known || d.Mobility == nil {
					t.Fatal("actual source boat missing", kind)
				}
				first := true
				s.Units = []engine.Unit{{ID: "boat", TypeID: kind, OwnerID: "7", TileID: "a", Domain: d.Domain, Movement: d.Movement, MaxMovement: d.Movement, FirstMove: &first, Health: d.Health, MaxHealth: d.Health, VisibilityRange: 5}}
				s.Tiles = []engine.Tile{{ID: "a", X: 0, Y: 0, Terrain: shallow, Open: true}, {ID: "deep", X: 1, Y: 0, Terrain: deep, Open: true}, {ID: "coast", X: 0, Y: 1, Terrain: shallow, Open: true}, {ID: "far", X: 1, Y: 1, Terrain: shallow, Open: true}}
				s, err = visibility.Update(s)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := engine.CanonicalStateJSON(s)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`INSERT INTO games(id,status,owner_account_id,updated_at) VALUES(44,'started',9,NOW());INSERT INTO game_players VALUES(7,44,9,'human'),(8,44,10,'human')`); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3)`, string(defs), hash, s.Rules.Version); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`INSERT INTO world_turn_states VALUES(44,1,0,0,$1::jsonb,NOW())`, string(raw)); err != nil {
					t.Fatal(err)
				}
				digest := func() string {
					t.Helper()
					var out []string
					for _, table := range []string{"games", "game_players", "world_snapshots", "world_turn_states", "gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
						var v string
						if err := db.Get(&v, `SELECT COALESCE(jsonb_agg(to_jsonb(x))::text,'null') FROM(SELECT * FROM pg_temp.`+table+` ORDER BY 1,2) x`); err != nil {
							t.Fatal(err)
						}
						out = append(out, v)
					}
					return strings.Join(out, "\n")
				}
				read := func() engine.State {
					t.Helper()
					row, err := store.New(db).ReadAggregate(44)
					if err != nil {
						t.Fatal(err)
					}
					state, err := engine.DecodeCanonicalStateJSON(row.CanonicalStateJSON)
					if err != nil {
						t.Fatal(err)
					}
					return state
				}
				sources := func() engine.Sources {
					return engine.Sources{Clock: fixedClock{time.Unix(100, 0).UTC()}, IDs: &fixedIDs{next: int(read().EventSequence)}, RNG: fixedRNG{}}
				}
				target := "deep"
				if kind == "UNIT_CATAMARAN" {
					before := digest()
					bad := CommandRequest{GameID: 44, ExpectedRevision: 0, CommandID: "illegal-ocean", IdempotencyKey: "illegal-ocean", Type: engine.CommandMoveUnit, Payload: []byte(`{"unit_id":"boat","path":["deep"]}`)}
					if _, err := New(store.New(db), sources()).ExecuteCommand(context.Background(), testSession(), bad); StatusCode(err) != 422 {
						t.Fatal("Coracle deep ocean accepted through actual gateway", err)
					}
					if digest() != before {
						t.Fatal("rejected Coracle changed SQL state/receipts/events/outbox")
					}
					target = "coast"
				}
				payload, _ := json.Marshal(map[string]any{"unit_id": "boat", "path": []string{target}})
				req := CommandRequest{GameID: 44, ExpectedRevision: 0, CommandID: "legal-boat", IdempotencyKey: "legal-boat", Type: engine.CommandMoveUnit, Payload: payload}
				before := digest()
				if _, err := db.Exec(`ALTER TABLE pg_temp.gameplay_event_outbox ADD CONSTRAINT reject_boat CHECK(sequence<0)`); err != nil {
					t.Fatal(err)
				}
				if _, err := New(store.New(db), sources()).ExecuteCommand(context.Background(), testSession(), req); StatusCode(err) != 500 {
					t.Fatal("late outbox failure not reached", err)
				}
				if digest() != before {
					t.Fatal("late failure retained boat/state/receipt/event prefix")
				}
				if _, err := db.Exec(`ALTER TABLE pg_temp.gameplay_event_outbox DROP CONSTRAINT reject_boat`); err != nil {
					t.Fatal(err)
				}
				result, err := New(store.New(db), sources()).ExecuteCommand(context.Background(), testSession(), req)
				if err != nil {
					t.Fatal("actual legal boat retry", err)
				}
				before = digest()
				replay, err := New(store.New(db), engine.Sources{Clock: fixedClock{time.Unix(100, 0).UTC()}, IDs: retainedOrderReplayIDs{}, RNG: retainedOrderReplayRNG{}}).ExecuteCommand(context.Background(), testSession(), req)
				if err != nil {
					t.Fatal("actual boat durable replay", err)
				}
				// The unselected legacy receipt promises exact JSON meaning, not
				// opaque byte order through PostgreSQL JSONB.
				firstJSON, err := json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}
				replayJSON, err := json.Marshal(replay)
				if err != nil {
					t.Fatal(err)
				}
				firstJSON, err = rules.CanonicalDefinitions(firstJSON)
				if err != nil {
					t.Fatal(err)
				}
				replayJSON, err = rules.CanonicalDefinitions(replayJSON)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(firstJSON, replayJSON) || digest() != before {
					t.Fatal("actual boat durable replay changed complete JSON meaning/state/artifacts")
				}
				// Deferred modes must execute the REAL queued body, not merely accept intent.
				if read().Units[0].TileID != target {
					for _, account := range []int{9, 10} {
						now := read()
						key := fmt.Sprint("close-", account)
						session := *testSession()
						session.AccountID = account
						_, err := New(store.New(db), sources()).ExecuteCommand(context.Background(), &session, CommandRequest{GameID: 44, ExpectedRevision: now.Revision, CommandID: key, IdempotencyKey: key, Type: engine.CommandRoundComplete, Payload: []byte(`{}`)})
						if err != nil {
							t.Fatal("actual deferred boat resolution", err, errors.Unwrap(err))
						}
					}
				}
				if read().Units[0].TileID != target {
					t.Fatal("accepted imported boat never executed", kind, mode, target)
				}
			})
		}
	}
}
