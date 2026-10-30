package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Diplomat::NextStrategicState directly SetStrategy(BARBARIAN) for ordinal0;
// the source reads NONE of the ordinary next-state dynamic callback predicates.
func TestEarlyCadenceBarbarianNextDoesNotRequireUnusedDynamicFacts(t *testing.T) {
	ctx := context.Background()
	state, _ := earlyCadenceFixture(t)
	files := originalPolicyTestFiles()
	files["personalities.txt"] = []byte(`ZERO {}`)
	files["strategies.txt"] = []byte(`STRATEGY_BARBARIAN { PublicWorksPercent 0 SciencePercent 0 ReadinessLevel 0 }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl.CatalogHash = program.ContentHash()
	in := ownedRallyPassInput(t, state)
	c, err := BindEarlyCadenceConstructor(ctx, in, program, "ZERO")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil || !step.Done || !step.Known || step.Command != nil || step.Work == nil {
		t.Fatal("direct barbarian reset required irrelevant dynamic facts", step, err)
	}
	saved := in
	saved.Work = &step.Work.Next
	if err := ValidateEarlyCadencePolicy(ctx, saved, program); err != nil {
		t.Fatal(err)
	}
	memory, err := StrategicCheckpointFromWork(ctx, saved)
	if err != nil || memory.Completed[4].Facts != nil || len(memory.Current.Composition.Overlays) != 0 {
		t.Fatal("barbarian next invented callback history", err)
	}
}
