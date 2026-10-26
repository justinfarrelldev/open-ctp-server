package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestDifficultyEconomyUsesSelectedEffectsAndKeepsHumanProduction(t *testing.T) {
	state := runtimeStartedState(t)
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	runtime.StartingAdvances = &rules.RuntimeStartingAdvances{DifficultyID: "medium", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "medium", Effects: &rules.DifficultyEffects{BaseContentment: 81, RiotChance: 100, MinBehind: 0.7, MaxBehind: 0.4, MinAhead: 0.9, MaxAhead: 1.5, Production: []rules.DifficultyAIBand{{MinBehind: 0.5, MaxBehind: 0.5, MinAhead: 0.5, MaxAhead: 0.5}}}}}}
	d := runtime.StartingAdvances.Difficulties[0].Effects
	d.Production = []rules.DifficultyAIBand{d.Production[0], d.Production[0], d.Production[0], d.Production[0], d.Production[0]}
	d.Technology = append([]rules.DifficultyAIBand(nil), d.Production...)
	d.Gold = append([]rules.DifficultyAIBand(nil), d.Production...)
	runtime.StartingAdvances.Version = rules.StartingAdvancePolicyVersion
	runtime.Ages = []rules.RuntimeAgeDefinition{{ID: "age", Index: 0}}
	runtime.StartAgeID, runtime.EndAgeID = "age", "age"
	runtime.Advances = append(runtime.Advances, rules.RuntimeAdvanceDefinition{ID: "advance", Cost: 10, AgeID: "age"})
	runtime.StartingAdvances.Difficulties[0].Chances = []rules.StartingAdvanceChance{{AdvanceID: "advance"}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rules.CompileRuntime(raw, hash); err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	if got := cityHappiness(state, City{OwnerID: state.Players[0].ID}); got != 81 {
		t.Fatalf("selected base happiness=%d", got)
	}
	item := ProductionItem{ID: "unit", Kind: ProductionUnit, Cost: 101}
	if got := difficultyProductionCost(state, state.Players[0].ID, item, runtime); got != 101 {
		t.Fatal("human production adjusted")
	}
	state.Players[0].Controller = ControllerAI
	if got := difficultyProductionCost(state, state.Players[0].ID, item, runtime); got != 51 {
		t.Fatalf("AI cost=%d", got)
	}
	item.Kind = ProductionWonder
	if got := difficultyProductionCost(state, state.Players[0].ID, item, runtime); got != 101 {
		t.Fatal("CTP2 does not apply AI cost adjustment to wonders")
	}
}
