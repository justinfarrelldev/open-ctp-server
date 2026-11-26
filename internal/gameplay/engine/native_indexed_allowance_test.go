package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestPreparedExplorationAllowanceMatchesFirstID(t *testing.T) {
	r := &rules.RuntimeRules{Movement: rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: "cheap", Cost: 1}, {ID: "expensive", Cost: 10}}}}
	for _, duplicate := range []bool{false, true} {
		state := State{Tiles: []Tile{{ID: "a", Terrain: "cheap"}, {ID: "b", X: 1, Terrain: "expensive"}}}
		if duplicate {
			state.Tiles[1].ID = "a"
		}
		p := preparedMovementRoute{state: state, runtime: r, spatial: prepareMovementSpatialIndex(state, "own", r)}
		u := Unit{OwnerID: "own", Movement: 3}
		for _, tile := range []Tile{state.Tiles[0], state.Tiles[1], {ID: "missing"}, {ID: "a", OwnerID: "other"}} {
			want, e := nativeExploreStepAllowed(state, r, u, tile)
			got, ge := p.exploreStepAllowed(context.Background(), u, tile)
			if want != got || e != ge {
				t.Fatalf("tile %s, duplicate %v: %t %v != %t %v", tile.ID, duplicate, got, ge, want, e)
			}
		}
	}
}
