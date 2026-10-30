package ai_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	_ "github.com/lib/pq"
)

type schedulerPostgresNoRNG struct{}

func (schedulerPostgresNoRNG) Next(string, uint64) (uint64, uint64) {
	panic("scheduler must not consume RNG")
}

// TEMP-only actual PostgreSQL boundary: real gateway projection/private input,
// actor-before-number SQL/history admission, runtime drain, ordinary bodies and
// opaque work survive JSONB and canonical restart after every command.
func TestSettlementSchedulerPostgresActualGatewayHistoryAndCanonicalRestart(t *testing.T) {
	t.Run("one-real-city", func(t *testing.T) { runSchedulerPostgresScenario(t, false) })
	t.Run("two-real-cities-then-ordinary-disband-loss", func(t *testing.T) { runSchedulerPostgresScenario(t, true) })
}
func runSchedulerPostgresScenario(t *testing.T, two bool) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for isolated TEMP-only actual scheduler acceptance")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{`CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`, `CREATE TEMP TABLE world_turn_states(game_id bigint PRIMARY KEY,state_schema_version int,revision bigint,last_event_sequence bigint,canonical_state_json jsonb)`, `CREATE TEMP TABLE world_snapshots(game_id bigint PRIMARY KEY,ruleset_canonical_json jsonb,ruleset_content_hash text,ruleset_version text)`} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	strategies := []string{}
	if two {
		strategies = append(strategies, `BASE {MinSettleScore 1 MinSettleDistance 3 DistanceModifierFactor -50 Special {AttackMatch 1 DefenseMatch 1 RangedMatch 1 BombardMatch 1 ValueMatch 1} GoalElement {Goal LAND Priority 500 MaxEval 2 MaxExec 2}}`)
	}
	state, policy := ai.SchedulerRuntimeFixtureForPostgresTest(t, strategies...)
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte(`"own"`), []byte(`"account-7"`))
	raw = bytes.ReplaceAll(raw, []byte(`"enemy"`), []byte(`"account-8"`))
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if two {
		unit := state.Units[0]
		unit.ID = "second-settler"
		unit.TileID = "t8-4"
		state.Units = append(state.Units, unit)
	}
	persist := func(events []engine.Event) {
		t.Helper()
		raw, err := engine.CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := db.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3) ON CONFLICT(game_id) DO NOTHING`, string(state.Rules.Definitions), state.Rules.ContentHash, state.Rules.Version); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO world_turn_states VALUES(44,1,$1,$2,$3::jsonb) ON CONFLICT(game_id) DO UPDATE SET revision=excluded.revision,last_event_sequence=excluded.last_event_sequence,canonical_state_json=excluded.canonical_state_json`, state.Revision, state.EventSequence, string(raw)); err != nil {
			t.Fatal(err)
		}
		for _, event := range events {
			value, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, event.Sequence, state.Revision, string(value)); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("scheduler-postgres"), RNG: schedulerPostgresNoRNG{}}
	gateway := service.NewAIGateway(service.New(store.New(db), sources))
	persist(nil)
	commands := []string{}
	found := false
	done := false
	for n := 0; n < 12; n++ {
		input, err := gateway.ControllerInput(ctx, 44, "account-7")
		if err != nil {
			t.Fatal(err)
		}
		if input.Projection.TurnContext.ActivePlayerID == "account-8" {
			next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("enemy-%d", n), ActorPlayerID: "account-8", Type: engine.CommandPass, Payload: []byte(`{}`)}, state.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			state = next
			persist(events)
			continue
		}
		var candidate *ai.Candidate
		commandID := fmt.Sprintf("body-%d", n)
		var work *engine.AIWorkTransition
		if n == 0 {
			batch, err := ai.NewControllerWorkBatch(ctx, input)
			if err != nil {
				t.Fatal(err)
			}
			if err := ai.InitializeSettlementRuntimeHistory(ctx, batch); err != nil {
				t.Fatal(err)
			}
			step, err := ai.StepSettlementScheduler(ctx, batch.Input(), policy)
			if err != nil {
				t.Fatal(err)
			}
			transition, err := ai.PrepareSettlementSchedulerCheckpoint(ctx, batch.Input(), policy, step.Runtime)
			if err != nil {
				t.Fatal(err)
			}
			if err := batch.Append(ctx, transition); err != nil {
				t.Fatal(err)
			}
			work, err = batch.Checkpoint(ctx)
			if err != nil {
				t.Fatal(err)
			}
			candidate = step.Command
			if step.CommandID != "" {
				commandID = step.CommandID
			}
		} else {
			step, err := ai.PlanSettlementSchedulerCommand(ctx, input, policy, gateway)
			if err != nil || !step.Known {
				t.Fatalf("actual SQL scheduler step%v/%v", step, err)
			}
			candidate, work = step.Command, step.Work
			if step.CommandID != "" {
				commandID = step.CommandID
			}
			if step.Finished {
				if candidate != nil {
					t.Fatal("land scheduler claimed whole-controller end-turn authority")
				}
				// TEST-ONLY overall-controller boundary for this isolated spent/consumed
				// settler scenario; production parent must complete every other phase.
				for _, unit := range input.Projection.Units {
					if unit.OwnerID == "account-7" && unit.Movement > 0 {
						t.Fatal("parent fixture actor not spent")
					}
				}
				for _, ad := range input.Projection.LegalActions {
					if ad.Command == engine.CommandPass || ad.Command == engine.CommandRoundComplete {
						candidate = &ai.Candidate{Type: ad.Command, Payload: ad.Payload}
						break
					}
				}
			}
			if candidate == nil {
				t.Fatal("isolated SQL scheduler fixture has no ordinary action")
			}
			if found && step.Finished {
				done = true
			}
		}
		bad := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: commandID, ActorPlayerID: "account-7", Type: engine.CommandFoundCity, Payload: []byte(`{}`), AI: work}
		if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
			t.Fatal("failed body persisted scheduler checkpoint")
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: bad.ID, ActorPlayerID: "account-7", Type: candidate.Type, Payload: candidate.Payload, AI: work}
		next, events, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
			t.Fatal("stale task work accepted")
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		persist(events)
		commands = append(commands, candidate.Type)
		found = found || candidate.Type == engine.CommandFoundCity
		if done {
			break
		}
	}
	want := []string{engine.CommandMoveUnit, engine.CommandPass, engine.CommandFoundCity, engine.CommandPass}
	if two {
		want = []string{engine.CommandMoveUnit, engine.CommandMoveUnit, engine.CommandPass, engine.CommandFoundCity, engine.CommandMoveUnit, engine.CommandFoundCity, engine.CommandPass}
	}
	if !done || !reflect.DeepEqual(commands, want) {
		t.Fatal("actual SQL/ordinary task lifecycle incomplete", commands)
	}
	input, err := gateway.ControllerInput(ctx, 44, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := ai.SettlementHistoryFromWork(ctx, input)
	if err != nil || saved == nil || len(saved.State.Cities) != map[bool]int{false: 1, true: 2}[two] {
		t.Fatal("actual SQL drain lost real founded city", err)
	}
	if saved.State.Cities[0].ID == "foreign-observed-center" {
		t.Fatal("foreign city entered own history")
	}
	if two {
		// Actual ordinary loss, not a removed snapshot entry or forged history fact.
		// Disband requires TWO owned cities and creates a real spent replacement unit.
		next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "enemy-before-disband", ActorPlayerID: "account-8", Type: engine.CommandPass, Payload: []byte(`{}`)}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		state = next
		persist(events)
		removed := saved.State.Cities[0]
		survivor := saved.State.Cities[1]
		if removed.X < survivor.X {
			removed, survivor = survivor, removed
		}
		payload, _ := json.Marshal(engine.CityIdentityPayload{CityID: removed.ID})
		next, events, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "ordinary-city-loss", ActorPlayerID: "account-7", Type: engine.CommandDisbandCity, Payload: payload}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		state = next
		persist(events)
		input, err = gateway.ControllerInput(ctx, 44, "account-7")
		if err != nil {
			t.Fatal(err)
		}
		batch, err := ai.NewControllerWorkBatch(ctx, input)
		if err != nil {
			t.Fatal(err)
		}
		if err := ai.DrainSettlementRuntimeHistory(ctx, batch, gateway); err != nil {
			t.Fatal(err)
		}
		lost, err := ai.SettlementHistoryFromWork(ctx, batch.Input())
		if err != nil || lost == nil || len(lost.State.Cities) != 1 || lost.State.Cities[0].ID != survivor.ID || lost.State.Bounds != saved.State.Bounds {
			t.Fatal("actual PostgreSQL city loss shrank native historical bounds or lost survivor", lost, err)
		}
		work, err := batch.Checkpoint(ctx)
		if err != nil || work == nil {
			t.Fatal(err)
		}
		// Couple drained history to a MEANINGFUL advertised ordinary fortification
		// of the replacement settler, never a bookkeeping pass or an invented build.
		var protect *ai.Candidate
		for _, ad := range input.Projection.LegalActions {
			if ad.Command == engine.CommandFortify {
				protect = &ai.Candidate{Type: ad.Command, Payload: ad.Payload}
				break
			}
		}
		if protect == nil {
			t.Fatal("ordinary replacement-unit fortification not advertised")
		}
		next, events, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "ordinary-post-loss-fortify", ActorPlayerID: "account-7", Type: protect.Type, Payload: protect.Payload, AI: work}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		persist(events)
		input, err = gateway.ControllerInput(ctx, 44, "account-7")
		if err != nil {
			t.Fatal(err)
		}
		lost, err = ai.SettlementHistoryFromWork(ctx, input)
		if err != nil || lost == nil || len(lost.State.Cities) != 1 || lost.State.Cities[0].ID != survivor.ID || lost.State.Bounds != saved.State.Bounds {
			t.Fatal("actual loss work did not survive meaningful command/JSONB/restart", err)
		}
	}

}
