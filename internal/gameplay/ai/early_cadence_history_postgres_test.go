package ai_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	_ "github.com/lib/pq"
)

type cadenceGatewayHistory struct {
	gateway   *service.AIGateway
	frontiers []int64
}

func (s *cadenceGatewayHistory) OrdinaryBodyObservationHistory(ctx context.Context, game int64, actor string, through int64, after ai.OrdinaryBodyHistoryCursor, limit int) (ai.OrdinaryBodyHistoryPage, error) {
	s.frontiers = append(s.frontiers, through)
	return s.gateway.OrdinaryBodyObservationHistory(ctx, game, actor, through, after, limit)
}

// Actual ordinary bodies -> canonical accepted events -> PostgreSQL JSONB ->
// REAL bounded AIGateway source -> old pending outcome -> next ordinary work CAS.
// Later government/research overwrites must not erase the actual earlier body.
func TestEarlyCadenceHistoryActualPostgresGatewayOverwriteRestartAndFiveCommands(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for isolated TEMP-table source recovery")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`,
		`CREATE TEMP TABLE world_turn_states(game_id bigint PRIMARY KEY,state_schema_version int,revision bigint,last_event_sequence bigint,canonical_state_json jsonb)`,
		`CREATE TEMP TABLE world_snapshots(game_id bigint PRIMARY KEY,ruleset_canonical_json jsonb,ruleset_content_hash text,ruleset_version text)`,
	} {
		if _, err = db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	state, program, sources := ai.EarlyCadenceHistoryTestFixture(t)
	if _, err = db.ExecContext(ctx, `INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3)`, string(state.Rules.Definitions), state.Rules.ContentHash, state.Rules.Version); err != nil {
		t.Fatal(err)
	}
	persist := func(state engine.State, events []engine.Event) {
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
		if _, err = tx.ExecContext(ctx, `INSERT INTO world_turn_states VALUES(44,$1,$2,$3,$4::jsonb) ON CONFLICT(game_id) DO UPDATE SET revision=EXCLUDED.revision,last_event_sequence=EXCLUDED.last_event_sequence,canonical_state_json=EXCLUDED.canonical_state_json`, state.SchemaVersion, state.Revision, state.EventSequence, string(raw)); err != nil {
			t.Fatal(err)
		}
		for _, event := range events {
			body, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, event.Sequence, state.Revision, string(body)); err != nil {
				t.Fatal(err)
			}
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	persist(state, nil)
	gateway := service.NewAIGateway(service.New(store.New(db), sources))
	input := func() ai.ControllerInput {
		t.Helper()
		in, err := gateway.ControllerInput(ctx, 44, "account-7")
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	apply := func(command engine.Command) {
		t.Helper()
		next, events, _, err := engine.Apply(state, command, state.Rules, sources)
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
		persist(state, events)
	}
	in := input()
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	request := ai.EarlyCadenceRequest{Constructor: &constructor}
	wanted := []string{engine.CommandSetGovernment, engine.CommandSetPublicWorksRate, engine.CommandSetScienceRate, engine.CommandSetResearch, engine.CommandSetReadiness}
	calls := state.RetailRNG.Calls
	for n, kind := range wanted {
		in = input()
		facts, err := ai.EarlyCadenceHistoryTestFacts(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		request.Facts = &facts
		step, err := ai.PlanEarlyCadence(ctx, in, program, request)
		if err != nil || step.Command == nil || step.Command.Type != kind {
			t.Fatal("source cadence after actual SQL body recovery", n, step, err)
		}
		batch, err := ai.NewControllerWorkBatch(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if err = batch.Append(ctx, step.Work); err != nil {
			t.Fatal(err)
		}
		work, err := batch.Checkpoint(ctx)
		if err != nil {
			t.Fatal(err)
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "account-7", Type: kind, Payload: step.Command.Payload, AI: work}
		before, _ := engine.CanonicalStateJSON(state)
		bad := command
		bad.Payload = []byte(`"bad"`)
		if _, _, _, err = engine.Apply(state, bad, state.Rules, sources); err == nil {
			t.Fatal("rejected body accepted recovered work")
		}
		after, _ := engine.CanonicalStateJSON(state)
		if string(before) != string(after) {
			t.Fatal("mechanical rejection changed work/state")
		}
		apply(command)
		bodyRevision, bodySequence, bodyTurn := state.Revision, state.EventSequence, state.Phase.Turn
		if _, _, _, err = engine.Apply(state, command, state.Rules, sources); err == nil {
			t.Fatal("stale source CAS accepted")
		}
		if n == 0 {
			apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-overwrite-government", ActorPlayerID: "account-7", Type: engine.CommandSetGovernment, Payload: []byte(`{"government_id":"FISCAL_G"}`)})
		}
		if kind == engine.CommandSetResearch {
			apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-overwrite-research", ActorPlayerID: "account-7", Type: engine.CommandSetResearch, Payload: []byte(`{"advance_id":"A"}`)})
		}
		in = input()
		noProof, err := ai.PlanEarlyCadence(ctx, in, program, ai.EarlyCadenceRequest{})
		if err != nil || noProof.Known || noProof.Command != nil {
			t.Fatal("snapshot/current scalar was used as historical proof", err)
		}
		recovery, err := ai.BeginEarlyCadenceBodyRecovery(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		source := &cadenceGatewayHistory{gateway: gateway}
		for !recovery.Complete() {
			next, err := ai.ReadEarlyCadenceBodyRecovery(ctx, in, *recovery, source, 1, 1)
			if err != nil {
				t.Fatal(err)
			}
			recovery = &next
		}
		outcome := recovery.Outcome()
		if outcome == nil || outcome.CommandID != command.ID || outcome.Revision != bodyRevision || outcome.Sequence != bodySequence || outcome.Turn != bodyTurn {
			t.Fatal("actual old body was relabelled by overwrite/current snapshot", outcome)
		}
		for _, frontier := range source.frontiers {
			if frontier != in.EventSequence {
				t.Fatal("history scan frontier changed across pages")
			}
		}
		if kind == engine.CommandSetResearch && (in.Projection.Research.TargetID != "A" || string(outcome.Body.Payload) != `{"advance_id":"Z"}`) {
			t.Fatal("old research body substituted from new target")
		}
		// Re-running the same drain after restart gives exact same owned proof.
		again, err := ai.BeginEarlyCadenceBodyRecovery(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		finished, err := ai.ReadEarlyCadenceBodyRecovery(ctx, in, *again, gateway, 1, 32)
		if err != nil || !reflect.DeepEqual(outcome, finished.Outcome()) {
			t.Fatal("history recovery restart mismatch", err)
		}
		request = ai.EarlyCadenceRequest{Outcomes: []ai.EarlyCadenceOutcome{*outcome}}
	}
	in = input()
	facts, err := ai.EarlyCadenceHistoryTestFacts(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	request.Facts = &facts
	done, err := ai.PlanEarlyCadence(ctx, in, program, request)
	if err != nil || !done.Done || done.Command != nil {
		t.Fatal("source cadence did not finish actual journalled bodies", done, err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-source-terminal-pass", ActorPlayerID: "account-7", Type: engine.CommandPass, AI: done.Work})
	memory, err := ai.StrategicCheckpointFromWork(ctx, input())
	if err != nil || memory.Phase != ai.EarlyCadenceDone || memory.Completed[3].Outcome.CommandType != engine.CommandSetResearch || string(memory.Completed[3].Outcome.Body.Payload) != `{"advance_id":"Z"}` {
		t.Fatal("canonical final work lost exact recovered history", err)
	}
	if state.RetailRNG.Calls != calls {
		t.Fatal("SQL recovery granted RNG advantage")
	}
	// Legacy unselected history stays unavailable, even with positive stored rows.
	state.AIControl.OrdinaryBodyHistoryVersion = ""
	persist(state, nil)
	if _, err = gateway.OrdinaryBodyObservationHistory(ctx, 44, "account-7", state.EventSequence, ai.OrdinaryBodyHistoryCursor{ActorOrdinal: -1}, 1); err == nil {
		t.Fatal("missing explicit ordinary history policy treated as known")
	}
}
