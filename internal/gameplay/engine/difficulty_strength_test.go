package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestDifficultyProductionStrengthIncludesOriginalAssetCategories(t *testing.T) {
	runtime := rules.RuntimeRules{Production: []rules.RuntimeProduction{{ID: "settler", Cost: 100}, {ID: "soldier", Cost: 41}, {ID: "temple", Cost: 20}, {ID: "wonder", Cost: 100}}}
	state := State{Players: []Player{{ID: "p", NationID: "n"}}, Units: []Unit{{OwnerID: "p", TypeID: "soldier", Attack: 1}, {OwnerID: "p", TypeID: "settler"}}, Cities: []City{{OwnerID: "p", Yields: Yield{Production: 10}, Buildings: []Building{{ID: "temple"}}}}, Wonders: []Wonder{{OwnerID: "p", ID: "wonder"}}}
	got := computeDifficultyStrengths(state, Nation{ID: "n"}, &runtime)
	if got.Production != 150 {
		t.Fatalf("military shields/2 + buildings + wonders + net production = %d want 150", got.Production)
	}
}
