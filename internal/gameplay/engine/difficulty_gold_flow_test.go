package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestGoldIncomeStrengthRejectsNegativePersistedCounters(t *testing.T) {
	state := runtimeStartedState(t)
	negative := -1
	state.Nations[0].GoldIncomeStrength = &negative
	if err := ValidateState(state); err == nil {
		t.Fatal("negative income strength accepted")
	}
}

func TestRetailAIGoldAdjustmentUsesGrossBeforeCrimeAndBuildingCosts(t *testing.T) {
	state := runtimeStartedState(t)
	state.Players[0].Controller = ControllerAI
	science := 0
	state.Nations[0].SciencePercent = &science
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	runtime.StartingAdvances = &rules.RuntimeStartingAdvances{DifficultyID: "medium", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "medium", Effects: &rules.DifficultyEffects{MinBehind: 0.7, MaxBehind: 0.4, MinAhead: 0.9, MaxAhead: 1.5, Gold: []rules.DifficultyAIBand{{MinBehind: 2, MaxBehind: 2, MinAhead: 2, MaxAhead: 2}}}}}}
	runtime.Movement.Terrains = []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 100, Domains: []string{DomainLand}, CityGold: 100}}
	state.Cities = []City{{ID: "city", OwnerID: "player-a", TileID: "tile-a", Population: 1, CrimePercent: 25, Buildings: []Building{{ID: "maintenance", Upkeep: 10}}}}
	state.Cities[0].Yields, err = cityYieldWithRuntime(state, state.Cities[0], runtime)
	if err != nil {
		t.Fatal(err)
	}
	advanceTreasury(&state, runtime)
	// Source: gross=100, crime=25, desired=200. Add desired-gross to net
	// income, then pay building upkeep: 75+100-10=165, NOT (100-10)*.75*2.
	if state.Nations[0].Gold != 165 {
		t.Fatalf("gross-income difficulty flow=%d want 165", state.Nations[0].Gold)
	}
}
