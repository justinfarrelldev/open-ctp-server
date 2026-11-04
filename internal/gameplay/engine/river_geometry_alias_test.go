package engine

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Frozen original lookup semantics: LAST coordinate row supplies geometry and
// river presence, but EffectiveTerrain resolves FIRST ID for its terrain. Direct
// Inspector compatibility is tested; duplicate IDs remain invalid at canonical
// command/projection admission and are never new gameplay permission.
func originalRiverGeometryForAlias(state State, tile Tile) *RiverGeometry {
	if !tile.River {
		return nil
	}
	coordinates := make(map[[2]int]Tile, len(state.Tiles))
	for _, row := range state.Tiles {
		coordinates[[2]int{row.X, row.Y}] = row
	}
	result := &RiverGeometry{Version: "ctp2-river-edges-v1", Beach: riverBeach(EffectiveTerrain(state, tile.ID)), ObservedRevision: state.Revision}
	for bit, delta := range [][2]int{{0, 1}, {-1, 0}, {0, -1}, {1, 0}} {
		x, y := tile.X+delta[0], tile.Y+delta[1]
		if delta[0] > 0 && x < tile.X || delta[0] < 0 && x > tile.X || delta[1] > 0 && y < tile.Y || delta[1] < 0 && y > tile.Y {
			continue
		}
		point, valid := state.coordinate(x, y)
		neighbor, known := coordinates[point]
		if valid && known && neighbor.ID != tile.ID && neighbor.River && !(result.Beach && riverBeach(EffectiveTerrain(state, neighbor.ID))) {
			result.Edges |= 1 << bit
		}
	}
	return result
}

func TestRiverGeometryRetainsFirstIDTerrainAndLastCoordinateAliases(t *testing.T) {
	for _, shape := range []string{topology.Flat, topology.Earth, topology.Donut} {
		for _, firstBeach := range []bool{false, true} {
			state := fixtureState()
			grid, err := topology.New(shape, 3, 2)
			if err != nil {
				t.Fatal(err)
			}
			state.Topology = &grid
			first, last := TerrainPlains, "beach"
			if firstBeach {
				first, last = last, first
			}
			state.Tiles = []Tile{{ID: "center", X: 0, Y: 0, Terrain: "beach", River: true}, {ID: "alias", X: 2, Y: 0, Terrain: first, River: true}, {ID: "alias", X: 0, Y: 1, Terrain: last, River: true}}
			state.Cities = nil
			inspector, err := NewInspector(state)
			if err != nil {
				t.Fatal(err)
			}
			got := inspector.Tile("center").RiverGeometry
			want := originalRiverGeometryForAlias(state, state.Tiles[0])
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("shape%s firstBeach%v: located terrain bypass changed legacy FIRST-ID terrain: got%+v want%+v", shape, firstBeach, got, want)
			}
			if err := ValidateState(state); err == nil {
				t.Fatal("direct read compatibility accidentally legalized duplicate canonical IDs")
			}
		}
	}
}
