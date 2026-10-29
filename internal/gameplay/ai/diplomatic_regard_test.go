package ai

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestOriginalRegardDecayRejectsMissingBlocks(t *testing.T) {
	policy, err := strategicPolicyProgram(t, false).Diplomacy("ROOT")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OriginalDiplomaticRegardDecays(policy); err == nil {
		t.Fatal("missing source decay blocks became fabricated zero coefficients")
	}
	if _, err := OriginalDiplomaticRegardDecays(nil); err == nil {
		t.Fatal("nil diplomacy decay policy accepted")
	}
}
func TestOriginalRegardDecayKnownConstructorZeroIsNotMissing(t *testing.T) {
	files := originalPolicyTestFiles()
	var text strings.Builder
	text.WriteString("DIPLOMACY_DEFAULT {")
	for _, name := range []string{"ScenarioEvent", "MilitaryPowerEvent", "MilitarySafetyEvent", "DiplomacyEvent", "GoldEvent", "KnowledgeEvent", "ProductionEvent"} {
		text.WriteString(name + " {} ")
	}
	text.WriteString("}")
	files["diplomacy.txt"] = []byte(text.String())
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := program.Diplomacy("DIPLOMACY_DEFAULT")
	if err != nil {
		t.Fatal(err)
	}
	decays, err := OriginalDiplomaticRegardDecays(policy)
	if err != nil {
		t.Fatal(err)
	}
	for _, decay := range decays {
		if decay == nil || decay.Positive != 0 || decay.Negative != 0 {
			t.Fatal("present source block constructor zero became absent/nonzero")
		}
	}
}

func TestSelectedOriginalRegardDecayAndEventPipeline(t *testing.T) {
	program := selectedOriginalPolicyProgram(t)
	policy, err := ComposeOriginalDiplomaticPolicy(context.Background(), program, "PERSONALITY_GHANDI", retail.DiplomaticStateObservation{ViewerID: "own", OpponentID: "enemy", Contact: true})
	if err != nil {
		t.Fatal(err)
	}
	decays, err := OriginalDiplomaticRegardDecays(policy.Diplomacy)
	if err != nil {
		t.Fatal(err)
	}
	// Selected DIPLOMACY_DEFAULT Scenario0.9 is inherited; MAKE_FRIEND overrides
	// military positive decay to0.95 while retaining negative0.9.
	if decays[retail.RegardScenario].Positive != 0.9 || decays[retail.RegardMilitaryPower].Positive != 0.95 || decays[retail.RegardMilitaryPower].Negative != 0.9 {
		t.Fatal("source inherited/overlaid decay values changed")
	}
	state := retail.DiplomaticRegardState{LastDecayRound: -1}
	state.Events[retail.RegardScenario] = []retail.DiplomaticRegardEvent{{Delta: 29, Turn: 1, Duration: -1, Explanation: "source-pipeline"}}
	result, err := retail.RecomputeDiplomaticRegard(context.Background(), state, retail.DiplomaticRegardRecompute{Round: 2, Decay: true, Base: 500, Decays: decays})
	if err != nil || result.Total != 526 {
		t.Fatalf("pinned personality -> diplomacy -> decay -> regard=%+v %v", result, err)
	}
	decays[retail.RegardScenario].Positive = 0
	again, err := OriginalDiplomaticRegardDecays(policy.Diplomacy)
	if err != nil || again[retail.RegardScenario].Positive != 0.9 {
		t.Fatal("decay projection aliases immutable program")
	}
}
