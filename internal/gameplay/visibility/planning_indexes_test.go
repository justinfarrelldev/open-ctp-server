package visibility

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Frozen quadratic ZOC oracle from planningTiles: current detected foreign
// sources only, ordinary eight-neighbor adjacency including tiny wrap seams.
func referencePlanningZOC(s engine.State, actor string, visible map[string]bool, result map[string]*TilePlanning) {
	for _, u := range s.Units {
		if u.OwnerID == actor || !u.ZOC || u.TransportID != "" || !unitVisibleToPlayer(s, actor, visible, u) {
			continue
		}
		for id, p := range result {
			to, _ := tileByID(s.Tiles, id)
			from, known := tileByID(s.Tiles, u.TileID)
			if known && s.Adjacent(from, to) {
				p.EnemyZOC = true
			}
		}
	}
}
func TestPlanningIndexedZOCMatchesOriginalVisibleOnlyAcrossGeometryAndStorageOrder(t *testing.T) {
	for _, shape := range []string{topology.Flat, topology.Earth, topology.Donut} {
		for _, size := range [][2]int{{1, 1}, {1, 4}, {2, 2}, {7, 5}} {
			t.Run(fmt.Sprint(shape, size), func(t *testing.T) {
				s := fixtureState()
				s.Topology = &topology.Grid{Shape: shape, Width: size[0], Height: size[1]}
				s.Tiles = nil
				s.Cities = nil
				s.Units = nil
				visible := map[string]bool{}
				actual := map[string]*TilePlanning{}
				expected := map[string]*TilePlanning{}
				for y := 0; y < size[1]; y++ {
					for x := 0; x < size[0]; x++ {
						id := fmt.Sprintf("%d:%d", x, y)
						s.Tiles = append(s.Tiles, engine.Tile{ID: id, X: x, Y: y, Terrain: engine.TerrainPlains})
						if (x+y)%3 != 2 {
							visible[id] = true
							actual[id] = &TilePlanning{Cost: 1}
							expected[id] = &TilePlanning{Cost: 1}
						}
					}
				}
				s.Units = []engine.Unit{{ID: "foreign", OwnerID: "b", TileID: s.Tiles[0].ID, ZOC: true}, {ID: "own", OwnerID: "a", TileID: s.Tiles[len(s.Tiles)-1].ID, ZOC: true}, {ID: "cargo", OwnerID: "b", TileID: s.Tiles[len(s.Tiles)-1].ID, ZOC: true, TransportID: "transport"}, {ID: "hidden", OwnerID: "b", TileID: s.Tiles[len(s.Tiles)-1].ID, ZOC: true, Effects: []engine.Effect{{Kind: engine.EffectStealth}}}}
				referencePlanningZOC(s, "a", visible, expected)
				markPlanningEnemyZOC(s, "a", visible, actual)
				if !reflect.DeepEqual(actual, expected) {
					t.Fatal("indexed ZOC changed visible/wrap/cargo/own/hidden facts", actual, expected)
				}
				for i, j := 0, len(s.Tiles)-1; i < j; i, j = i+1, j-1 {
					s.Tiles[i], s.Tiles[j] = s.Tiles[j], s.Tiles[i]
				}
				again := map[string]*TilePlanning{}
				for id := range actual {
					again[id] = &TilePlanning{Cost: 1}
				}
				markPlanningEnemyZOC(s, "a", visible, again)
				if !reflect.DeepEqual(again, expected) {
					t.Fatal("ZOC depends on storage order")
				}
			})
		}
	}
}
