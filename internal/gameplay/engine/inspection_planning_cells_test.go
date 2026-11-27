package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestCurrentPlanningCellsAvailableDoesNotReinspectFog(t *testing.T) {
	// Both viewers remember this cell; only the second currently sees it. A
	// missing current movement definition cannot invalidate the first's read.
	state := State{Tiles: []Tile{{ID: "remembered", Terrain: "missing"}}, Rules: RulesPin{ContentHash: "pin"}}
	inspector := Inspector{state: state, runtime: &rules.RuntimeRules{ContentHash: "pin", NativeCellObjectsVersion: rules.NativeCellObjectsVersion, Movement: rules.RuntimeMovement{Configured: true}}}
	rows := []int{0}
	if !inspector.CurrentPlanningCellsAvailable("a", map[string]bool{}, rows) {
		t.Fatal("malformed hidden terrain affected viewer a")
	}
	if inspector.CurrentPlanningCellsAvailable("b", map[string]bool{"remembered": true}, rows) {
		t.Fatal("missing terrain definition did not require full viewer error")
	}
}
