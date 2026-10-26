package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"path/filepath"
	"testing"
)

func TestRetailScienceHasNoFreePointAndUsesOriginalSplitRounding(t *testing.T) {
	db, err := rules.LoadRetailRulesFromDirectory(filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.ProjectRetailRuntime(db)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := runtimeStartedState(t)
	state.Rules = RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	if got := effectiveResearchRate(state, state.Nations[0]); got != 0 {
		t.Fatalf("retail granted %d science before founding a city", got)
	}
	percent := 50
	state.Nations[0].SciencePercent = &percent
	state.Cities = []City{{ID: "city", OwnerID: "player-a", Yields: Yield{Gold: 1, HasGoldFlow: true, GrossGoldBeforeCosts: 3}}}
	if got := effectiveResearchRate(state, state.Nations[0]); got != 2 {
		t.Fatalf("retail science=%d want ceil(3*.5)=2 before maintenance", got)
	}
	state.Cities[0].Yields.GoldCrimePercent = 50
	if got := effectiveResearchRate(state, state.Nations[0]); got != 1 {
		t.Fatalf("retail science crime rounding=%d want 1", got)
	}
}
