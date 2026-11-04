package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestPlanningZOCRetainsFullScanLegacyGeometry(t *testing.T) {
	for _, shape := range []string{"", topology.Flat, topology.Earth, topology.Donut} {
		t.Run(shape, func(t *testing.T) {
			for _, extreme := range []bool{false, true} {
				state := fixtureState()
				state.Topology = nil
				state.Cities = nil
				if shape != "" {
					state.Topology = &topology.Grid{Shape: shape, Width: 3, Height: 3}
				}
				state.Tiles = []engine.Tile{{ID: "origin", X: 0, Y: 0}, {ID: "source", X: 8, Y: 8}, {ID: "neighbor", X: 9, Y: 8}}
				if extreme {
					state.Tiles[1].X = int(^uint(0) >> 1)
					state.Tiles[1].Y = 0
					state.Tiles[2].X = -int(^uint(0)>>1) - 1
					state.Tiles[2].Y = 0
				}
				state.Units = []engine.Unit{{ID: "foreign", OwnerID: "b", TileID: "source", ZOC: true}}
				visible := map[string]bool{"origin": true, "source": true, "neighbor": true}
				actual := map[string]*TilePlanning{"origin": {}, "source": {}, "neighbor": {}}
				expected := map[string]*TilePlanning{"origin": {}, "source": {}, "neighbor": {}}
				referencePlanningZOC(state, "a", visible, expected)
				markPlanningEnemyZOC(state, "a", visible, actual)
				if !reflect.DeepEqual(actual, expected) {
					t.Fatal("geometry shortcut changed original current-source ZOC", shape, extreme, actual, expected)
				}
			}
		})
	}
}
