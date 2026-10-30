package engine

import (
	"bytes"
	"reflect"
	"slices"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Provenance: Advances::GetCost, DiffDB::{GetAI*Adjustment}, bldque.cpp
// GetCost and Player::BeginTurn. Explicit deviation: controller-neutral v1
// excludes both AI rank-dependent adjustments and human-only science discounts.
// Fixed round/seed are inherited from runtimeStartedState; no draw is permitted.
func TestControllerNeutralStartingAdvancesShareHumanChancesCapsAndDraws(t *testing.T) {
	state, runtime := startingAdvanceFixture()
	band := rules.DifficultyAIBand{MinBehind: 1, MaxBehind: 1, MinAhead: 1, MaxAhead: 1}
	bands := []rules.DifficultyAIBand{band, band, band, band, band}
	runtime.StartingAdvances.Difficulties[0].Effects = &rules.DifficultyEffects{ControllerPolicy: rules.ControllerNeutralDifficultyV1, MinBehind: .7, MaxBehind: .4, MinAhead: .9, MaxAhead: 1.5, Technology: bands, Production: bands, Gold: bands}
	draws := map[string]int{}
	next, err := InitializeStartingAdvances(state, &runtime, func(actor string) int { draws[actor]++; return 0 })
	if err != nil {
		t.Fatal(err)
	}
	for _, nation := range next.Nations {
		if !slices.Equal(nation.Advances, []string{"b", "late", "tool"}) {
			t.Fatalf("controller grant=%v want human baseline b,late,tool", nation.Advances)
		}
	}
	if draws["player-a"] != 1 || draws["player-b"] != 1 {
		t.Fatalf("controller RNG chronology=%v", draws)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := InitializeStartingAdvances(restored, &runtime, func(string) int { t.Fatal("restart drew again"); return 0 })
	if err != nil {
		t.Fatal(err)
	}
	replay, err := CanonicalStateJSON(replayed)
	if err != nil || !bytes.Equal(raw, replay) {
		t.Fatalf("restart changed state: %v", err)
	}
}

func TestControllerNeutralDifficultyHasExactSharedCostsAndNoHiddenRankDependency(t *testing.T) {
	state := runtimeStartedState(t)
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	band := rules.DifficultyAIBand{MinBehind: .5, MaxBehind: .5, MinAhead: .5, MaxAhead: .5}
	effects := &rules.DifficultyEffects{ControllerPolicy: "ctp2-controller-neutral-v1", ScienceHandicap: 20, HumanScienceBonus: -.4, MinBehind: .7, MaxBehind: .4, MinAhead: .9, MaxAhead: 1.5, Technology: []rules.DifficultyAIBand{band}, Production: []rules.DifficultyAIBand{band}, Gold: []rules.DifficultyAIBand{band}}
	runtime.StartingAdvances = &rules.RuntimeStartingAdvances{DifficultyID: "beginner", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "beginner", Effects: effects}}}
	nation := state.Nations[0]
	nation.Advances = []string{"a", "b", "c"}
	before := state.RetailRNG
	item := ProductionItem{ID: "unit", Kind: ProductionUnit, Cost: 101}
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		state.Players[0].Controller = controller
		for _, foreignStrength := range []int{0, 1000000} {
			other := &state.Nations[len(state.Nations)-1]
			other.Gold = foreignStrength
			other.GoldIncomeStrength = &foreignStrength
			other.DifficultyStrengths = &DifficultyStrengths{Knowledge: foreignStrength, Production: foreignStrength}
			state.Cities = []City{{ID: "foreign", OwnerID: state.Players[len(state.Players)-1].ID, Yields: Yield{Production: foreignStrength, Gold: foreignStrength}}}
			if got := researchCost(state, nation, rules.RuntimeAdvanceDefinition{ID: "new", Cost: 101}, runtime); got != 161 {
				t.Fatalf("%s research cost=%d want 101+20*3", controller, got)
			}
			if got := difficultyProductionCost(state, state.Players[0].ID, item, runtime); got != 101 {
				t.Fatalf("%s production=%d want 101", controller, got)
			}
			if got := adjustedDifficultyIncome(state, nation, runtime, 100, 73); got != 73 {
				t.Fatalf("%s income=%d want actual net 73", controller, got)
			}
		}
	}
	if !reflect.DeepEqual(before, state.RetailRNG) {
		t.Fatal("cost lookup consumed RNG")
	}
	// Neutrality must also bypass lossy native float adjustment for exact large
	// ordinary values; a multiplier of one is not an integer identity above 2^53.
	large := int(1<<53) + 1
	if got := adjustedDifficultyIncome(state, nation, runtime, large, large-3); got != large-3 {
		t.Fatalf("neutral large net=%d want %d", got, large-3)
	}
	item.Cost = large
	if got := difficultyProductionCost(state, state.Players[0].ID, item, runtime); got != large {
		t.Fatalf("neutral large cost=%d want %d", got, large)
	}
	item.Cost = 101
	// Explicit omission preserves old policy, not an automatic migration.
	effects.ControllerPolicy = ""
	state.Players[0].Controller = ControllerHuman
	if got := researchCost(state, nation, rules.RuntimeAdvanceDefinition{Cost: 101}, runtime); got != 97 {
		t.Fatalf("legacy human=%d", got)
	}
	state.Players[0].Controller = ControllerAI
	if got := difficultyProductionCost(state, state.Players[0].ID, item, runtime); got != 51 {
		t.Fatalf("legacy AI=%d", got)
	}
}
