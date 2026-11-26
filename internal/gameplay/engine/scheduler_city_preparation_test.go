package engine

import "testing"

func TestCityGoalScanReusesOnlyPolicy(t *testing.T) {
	s := establishedSlotState(t)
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
			e := g.Evaluation
			if e == nil || e.CityDecision == nil {
				continue
			}
			refs := newNativeSchedulerReferenceValidator(s, e.Callback.Actor, r)
			scan := nativeExploreStaticPreparation{runtime: r, scanProgram: program, rulesHash: s.Rules.ContentHash}
			measure := func(p *nativeExploreStaticPreparation) float64 {
				return testing.AllocsPerRun(10, func() {
					if err := p.validateCityEvaluation(g, refs); err != nil {
						t.Fatal(err)
					}
				})
			}
			cold, warm := measure(nil), measure(&scan)
			if warm >= cold*.7 {
				t.Fatalf("city goal allocations %.0f vs %.0f", warm, cold)
			}
			t.Logf("fresh %.0f warm %.0f", cold, warm)
			decision := *e.CityDecision
			decision.Priority++
			changed := *e
			changed.CityDecision = &decision
			g.Evaluation = &changed
			if scan.validateCityEvaluation(g, refs) == nil {
				t.Fatal("changed estimate survived warm policy")
			}
			return
		}
	}
	t.Fatal("missing captured city decision")
}
