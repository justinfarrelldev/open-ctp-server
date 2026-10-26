package rules

import "testing"

func TestDifficultyEffectsRejectMalformedPinsAndDoNotAliasCatalog(t *testing.T) {
	db, err := LoadRetailRulesFromDirectory(localRetailGameDataRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*DifficultyEffects){
		func(d *DifficultyEffects) { d.ScienceHandicap = -1 },
		func(d *DifficultyEffects) { d.AIStartingUnits = -1 },
		func(d *DifficultyEffects) { d.AIStartingUnits = 1000000 },
		func(d *DifficultyEffects) { d.ExtraSettlerThreshold = -1 },
		func(d *DifficultyEffects) { d.HumanScienceBonus = -1 },
		func(d *DifficultyEffects) { d.Technology = nil },
		func(d *DifficultyEffects) { d.Production[0].MaxAhead = -2 },
		func(d *DifficultyEffects) { d.MinBehind = d.MaxBehind },
		func(d *DifficultyEffects) { d.RiotChance = -1 },
	} {
		runtime := ProjectRetailRuntime(db)
		mutate(runtime.StartingAdvances.Difficulties[0].Effects)
		raw, hash, err := CanonicalRuntimeDefinitions(runtime)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompileRuntime(raw, hash); err == nil {
			t.Fatal("malformed difficulty accepted")
		}
		if db.StartingAdvanceDifficulties[0].Effects.ScienceHandicap != 20 || len(db.StartingAdvanceDifficulties[0].Effects.Technology) != 5 {
			t.Fatal("runtime mutations changed imported catalog")
		}
	}
}
