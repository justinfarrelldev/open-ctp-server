package ai_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func newV2ManagementDatabase(t *testing.T, mode string) *evidenceDatabase {
	t.Helper()
	return newEvidenceDatabase(t, mode, func(s *engine.State) {
		for n := range s.Players {
			s.Players[n].Controller = engine.ControllerAI
		}
		if mode == "hybrid" {
			s.Policy.Wars = []engine.TurnPolicyWar{{A: "account-7", B: "account-8"}}
		}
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
		s.AIControl.RulesHash = hash
	})
}
func TestEarlyCadenceV2ActualPostgresEveryPendingPhaseExpiresWithExactPrefixAndRetainedStrategy(t *testing.T) {
	kinds := []string{engine.CommandSetGovernment, engine.CommandSetPublicWorksRate, engine.CommandSetScienceRate, engine.CommandSetResearch, engine.CommandSetReadiness}
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for target, kind := range kinds {
			for _, known := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/proof-%v", mode, kind, known), func(t *testing.T) {
					f := newV2ManagementDatabase(t, mode)
					ctx := context.Background()
					in := f.input(t)
					constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
					if err != nil {
						t.Fatal(err)
					}
					request := ai.EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: ai.EarlyCadenceReconciliationVersion}
					for n := 0; n <= target; n++ {
						in = f.input(t)
						step, err := ai.PlanEarlyCadence(ctx, in, f.program, request)
						if err != nil || step.Command == nil || step.Command.Type != kinds[n] {
							t.Fatal("source body order", step, err)
						}
						f.submit(t, step.CommandID, step.Command.Type, step.Command.Payload, step.Work)
						outcome := f.recover(t)
						fresh := f.input(t)
						facts, err := ai.EarlyCadenceHistoryTestFacts(ctx, fresh)
						if err != nil {
							t.Fatal(err)
						}
						request = ai.EarlyCadenceRequest{Facts: &facts, Outcomes: []ai.EarlyCadenceOutcome{outcome}}
					}
					before, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
					if err != nil {
						t.Fatal(err)
					}
					oldProof := request.Outcomes[0]
					closeEvidenceRound(t, f)
					fresh := f.input(t)
					facts, err := ai.EarlyCadenceHistoryTestFacts(ctx, fresh)
					if err != nil {
						t.Fatal(err)
					}
					request = ai.EarlyCadenceRequest{Facts: &facts}
					if known {
						request.Outcomes = []ai.EarlyCadenceOutcome{oldProof}
					}
					next, err := ai.PlanEarlyCadence(ctx, fresh, f.program, request)
					if err != nil || next.Work == nil || next.Command == nil {
						t.Fatal("new current policy cannot progress", next, err)
					}
					calls := f.state.RetailRNG.Calls
					f.submit(t, next.CommandID, next.Command.Type, next.Command.Payload, next.Work)
					saved, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
					if err != nil {
						t.Fatal(err)
					}
					archive := saved.Reconciliation.LastArchive
					if archive.Disposition != "EXPIRED" || archive.Invocation.Phase != before.Phase || !reflect.DeepEqual(archive.Invocation.Completed, before.Completed) || !reflect.DeepEqual(archive.Invocation.Pending, before.Pending) || !reflect.DeepEqual(archive.Invocation.Current, before.Current) || !reflect.DeepEqual(saved.Previous, before.Current) || f.state.RetailRNG.Calls != calls {
						t.Fatal("old prefix/pending/retained source policy/effect state rebound")
					}
					settled := saved.Reconciliation.Settled[0]
					if known {
						if settled.Outcome == nil || !reflect.DeepEqual(*settled.Outcome, oldProof) {
							t.Fatal("historical effect turn/body relabelled")
						}
					} else if settled.Disposition != "UNKNOWN" || settled.Outcome != nil {
						t.Fatal("missing historical body falsely completed")
					}
				})
			}
		}
	}
}
