package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestPlanningIndexedZOCRetainsLegacyFirstIDsAndEveryCoordinateAlias(t *testing.T) {
	for _, duplicateSource := range []bool{false, true} {
		s := fixtureState()
		s.Topology = nil
		s.Tiles = []engine.Tile{{ID: "source", X: 2, Y: 2}, {ID: "first", X: 1, Y: 1}, {ID: "alias", X: 1, Y: 1}}
		s.Units = []engine.Unit{{ID: "enemy", OwnerID: "b", TileID: "source", ZOC: true}}
		if duplicateSource {
			s.Tiles = append(s.Tiles, engine.Tile{ID: "source", X: 30, Y: 30})
		}
		visible := map[string]bool{"source": true, "first": true, "alias": true}
		actual := map[string]*TilePlanning{"first": {}, "alias": {}}
		expected := map[string]*TilePlanning{"first": {}, "alias": {}}
		referencePlanningZOC(s, "a", visible, expected)
		markPlanningEnemyZOC(s, "a", visible, actual)
		if !reflect.DeepEqual(actual, expected) {
			t.Fatal("legacy coordinate/ID aliases changed ZOC", duplicateSource, actual, expected)
		}
	}
}
