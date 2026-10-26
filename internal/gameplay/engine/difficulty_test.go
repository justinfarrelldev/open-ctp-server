package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestDifficultyResearchCostMatchesAdvancesGetCost(t *testing.T) {
	state := runtimeStartedState(t)
	nation := state.Nations[0]
	nation.Advances = []string{"a", "b", "c"}
	runtime := &rules.RuntimeRules{StartingAdvances: &rules.RuntimeStartingAdvances{DifficultyID: "beginner", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "beginner", Effects: &rules.DifficultyEffects{ScienceHandicap: 20, HumanScienceBonus: -0.4, MinBehind: 0.7, MaxBehind: 0.4, MinAhead: 0.9, MaxAhead: 1.5, Technology: []rules.DifficultyAIBand{{MinBehind: 1, MaxBehind: 0.7, MinAhead: 1, MaxAhead: 1.3}}}}}}}
	advance := rules.RuntimeAdvanceDefinition{ID: "new", Cost: 101}
	// cost=101+20*3; human adds ceil(161 * -.4) = -64.
	if got := researchCost(state, nation, advance, runtime); got != 97 {
		t.Fatalf("human cost = %d want 97", got)
	}
	state.Players[0].Controller = ControllerAI
	if got := researchCost(state, nation, advance, runtime); got != 170 {
		t.Fatalf("AI cost = %d want ceil(161*1.05)=170", got)
	}
	if got := researchCost(state, nation, advance, nil); got != 101 {
		t.Fatal("legacy rules were changed")
	}
}
