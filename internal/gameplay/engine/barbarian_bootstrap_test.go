package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"path/filepath"
	"slices"
	"testing"
)

func TestBarbarianBootstrapRetainsOriginalAIStartingNationAndExploredTerrain(t *testing.T) {
	db, err := rules.LoadRetailRulesFromDirectory(filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.ProjectRetailRuntime(db)
	runtime.StartingAdvances.DifficultyID = "hard"
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := runtimeStartedState(t)
	original := ctp2rng.New(1)
	state.RetailRNG = &original
	state.Rules = RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	state, err = InitializeBarbarianPolicy(state, &runtime, "barbarian", func(string) int { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Players) != 2 {
		t.Fatal("empty neutral faction consumed an empire slot")
	}
	if state.Barbarians == nil || state.Barbarians.NationTemplate == nil {
		t.Fatal("neutral initial civilization was not persisted")
	}
	n := state.Barbarians.NationTemplate
	if n.Gold != 1000 || n.PublicWorks != 200 || !slices.Contains(n.Advances, "ADVANCE_TOOLMAKING") || n.ResearchTargetID == "" {
		t.Fatalf("neutral Player::InitPlayer effects missing: %+v", n)
	}
	known := 0
	for _, fact := range state.Fog {
		if fact.PlayerID == "barbarian" {
			known++
			if fact.CityID != "" || fact.OwnerID != nil {
				t.Fatal("initial explored terrain revealed future owners/cities")
			}
		}
	}
	if known != len(state.Tiles) {
		t.Fatal("Vandals did not start with the world explored")
	}
}
