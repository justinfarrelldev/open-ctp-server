package ai_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CtpAi::BeginTurn country callbacks execute in this invocation in all modes.
// Actual PG16 canonical records (not acceptance) authenticate all five bodies
// through the same locked ordinary command+memory transaction, with restart.
func TestManagementTimingActualPostgresFiveBodiesSameInvocation(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			f := newEvidenceDatabase(t, mode, func(s *engine.State) {
				runtime, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
				if err != nil {
					t.Fatal(err)
				}
				runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
				raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
				if err != nil {
					t.Fatal(err)
				}
				s.Rules.Definitions = raw
				s.Rules.ContentHash = hash
				s.AIControl.RulesHash = hash // fresh fixture, before any actor work
			})
			ctx := context.Background()
			in := f.input(t)
			constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
			if err != nil {
				t.Fatal(err)
			}
			request := ai.EarlyCadenceRequest{Constructor: &constructor}
			turn := in.Projection.Turn
			policy := f.state.Policy
			rng := f.state.RetailRNG.Calls
			for _, kind := range []string{engine.CommandSetGovernment, engine.CommandSetPublicWorksRate, engine.CommandSetScienceRate, engine.CommandSetResearch, engine.CommandSetReadiness} {
				in = f.input(t)
				step, err := ai.PlanEarlyCadence(ctx, in, f.program, request)
				if err != nil || step.Command == nil || step.Command.Type != kind {
					t.Fatalf("%s: %+v %v", kind, step, err)
				}
				f.submit(t, step.CommandID, kind, step.Command.Payload, step.Work)
				if f.state.Phase.Turn != turn || !reflect.DeepEqual(f.state.Policy, policy) || f.state.RetailRNG.Calls != rng {
					t.Fatal("management advanced/queued/consumed RNG", kind)
				}
				// Re-read through real actor-scoped body history and fresh work input.
				proof := f.recover(t)
				if proof.Body == nil || proof.Body.EventType != engine.OrdinaryBodyEventType(kind) || proof.Turn != turn {
					t.Fatal("actual execution proof unavailable", kind)
				}
				fresh := f.input(t)
				facts, err := ai.EarlyCadenceHistoryTestFacts(ctx, fresh)
				if err != nil {
					t.Fatal(err)
				}
				request = ai.EarlyCadenceRequest{Facts: &facts, Outcomes: []ai.EarlyCadenceOutcome{proof}}
			}
			done, err := ai.PlanEarlyCadence(ctx, f.input(t), f.program, request)
			if err != nil || !done.Done || done.Command != nil {
				t.Fatal("five actual source bodies did not complete", err)
			}
			terminal := engine.CommandPass
			if mode == "hybrid" || mode == "simultaneous" {
				terminal = engine.CommandRoundComplete
			}
			f.submit(t, "source-final-ordinary-close", terminal, nil, done.Work)
			memory, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
			if err != nil || memory.Phase != ai.EarlyCadenceDone || len(memory.Completed) != 6 {
				t.Fatal("actual five-body memory not durable", err)
			}
		})
	}
}
