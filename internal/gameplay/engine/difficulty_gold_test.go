package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestDifficultyAIGoldAdjustsIncomeNotTreasury(t *testing.T) {
	state := runtimeStartedState(t)
	state.Players[0].Controller = ControllerAI
	state.Nations[0].Gold = 10000
	science := 50
	state.Nations[0].SciencePercent = &science
	state.Cities = []City{{ID: "city", OwnerID: "player-a", Yields: Yield{Gold: 100}}}
	runtime := &rules.RuntimeRules{StartingAdvances: &rules.RuntimeStartingAdvances{DifficultyID: "medium", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "medium", Effects: &rules.DifficultyEffects{MinBehind: 0.7, MaxBehind: 0.4, MinAhead: 0.9, MaxAhead: 1.5, Gold: []rules.DifficultyAIBand{{MinBehind: 2, MaxBehind: 2, MinAhead: 2, MaxAhead: 2}}}}}}}
	state.Wonders = []Wonder{{ID: "bonus", OwnerID: "player-a", Effects: []Effect{{ID: "gold", Kind: EffectBonusGold, Value: 20}}}}
	advanceTreasury(&state, runtime)
	// Wonder income is added after Player's AI gross-income adjustment.
	// Selected science allocation is 50%; 50 income becomes 100, not 2*treasury.
	if state.Nations[0].Gold != 10120 {
		t.Fatalf("adjusted treasury=%d", state.Nations[0].Gold)
	}
}
