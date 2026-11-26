package engine

import "testing"

func TestSchedulerSettlementDecisionPreparation(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	program, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		for _, g := range slot.Goals {
			if g.Evaluation == nil || g.Evaluation.SettlementDecision == nil {
				continue
			}
			p := nativeExploreStaticPreparation{runtime: r, rulesHash: s.Rules.ContentHash, scanProgram: program}
			measure := func(prep *nativeExploreStaticPreparation) float64 {
				return testing.AllocsPerRun(8, func() {
					if err := prep.validateSettlementDecision(s.Rules.ContentHash, g, r); err != nil {
						t.Fatal(err)
					}
				})
			}
			cold, warm := measure(nil), measure(&p)
			t.Logf("one settlement decision: fresh %.0f warm %.0f allocations", cold, warm)
			if warm >= cold*.65 {
				t.Fatal("recomputed static settlement inputs")
			}
			bad := *g.Evaluation.SettlementDecision
			bad.Priority++
			e := *g.Evaluation
			e.SettlementDecision = &bad
			g.Evaluation = &e
			if p.validateSettlementDecision(s.Rules.ContentHash, g, r) == nil {
				t.Fatal("accepted different decision")
			}
			return
		}
	}
	t.Fatal("missing settlement decision")
}
