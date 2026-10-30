package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// OriginalAIProgram canonicalizes references to the admitted source spelling.
// Native callback names are case-insensitive lookups, not alternate identities.
func TestEarlyCadenceRetainedBaseUsesCanonicalAdmittedRecordSpelling(t *testing.T) {
	ctx := context.Background()
	state, _ := earlyCadenceFixture(t)
	files := originalPolicyTestFiles()
	files["personalities.txt"] = []byte(`ZERO {} LEADER { Discovery:Military }`)
	files["strategies.txt"] = []byte(`strategy_militarist_default { Government NEXT_G PublicWorksPercent 58 SciencePercent 100 ReadinessLevel 1 } strategy_defense_high { ReadinessLevel 2 } strategy_settle_compact {}`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Government", IDs: []string{"NEXT_G"}}}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl.CatalogHash = program.ContentHash()
	in := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetGovernment {
		t.Fatal("native callback spelling rebound admitted canonical record", step, err)
	}
	saved := in
	saved.Work = &step.Work.Next
	if err := ValidateEarlyCadencePolicy(ctx, saved, program); err != nil {
		t.Fatal(err)
	}
	memory, err := StrategicCheckpointFromWork(ctx, saved)
	if err != nil || memory.Current.Composition.Base != "strategy_militarist_default" {
		t.Fatal("source spelling lost", memory, err)
	}
	state, _, _ = runEarlyCadenceBodies(t, state, program, true, "")
	memory, err = StrategicCheckpointFromWork(ctx, ownedRallyPassInput(t, state))
	if err != nil || len(memory.Current.Composition.Overlays) != 2 || memory.Current.Composition.Overlays[0] != "strategy_defense_high" || memory.Current.Composition.Overlays[1] != "strategy_settle_compact" {
		t.Fatal("callback spelling replaced admitted overlay identities", memory, err)
	}
}
