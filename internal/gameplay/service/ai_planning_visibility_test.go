package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Execution records current sight before dispatch. If a callback changes sight
// before requesting its observer, even equal actor, command frontier, work and
// unit positions do not identify equivalent planning and execution inputs.
func TestNativePlanningAndExecutionVisibilityAtSameFrontier(t *testing.T) {
	const actor = "account-7"
	planning := controllerInputState(t)
	planning.Revision, planning.EventSequence = 2, 2
	planning.Tiles = []engine.Tile{{ID: "old", Terrain: engine.TerrainForest, Open: true}, {ID: "new", X: 20, Terrain: engine.TerrainPlains, Open: true}}
	planning.Units = []engine.Unit{{ID: "scout", OwnerID: actor, TileID: "old", Domain: engine.DomainLand}}
	executing, err := visibility.Update(planning)
	if err != nil {
		t.Fatal(err)
	}
	// Model a sight-changing callback on both trials without advancing revision.
	planning.Units = append([]engine.Unit(nil), planning.Units...)
	executing.Units = append([]engine.Unit(nil), executing.Units...)
	planning.Units[0].TileID, executing.Units[0].TileID = "new", "new"
	p, err := controllerInputFromSnapshot(context.Background(), planning, 44, actor)
	if err != nil {
		t.Fatal(err)
	}
	e, err := controllerInputFromSnapshot(context.Background(), executing, 44, actor)
	if err != nil {
		t.Fatal(err)
	}
	if p.Identity() != e.Identity() || !reflect.DeepEqual(p.Work, e.Work) || p.EventSequence != e.EventSequence || p.Projection.Revision != e.Projection.Revision {
		t.Fatal("unequal comparison roots")
	}
	if len(p.Projection.Tiles) != 1 || p.Projection.Tiles[0].ID != "new" {
		t.Fatal("planning trial acquired the command gateway's pre-dispatch memory")
	}
	for _, tile := range e.Projection.Tiles {
		if tile.ID == "old" && tile.Stale && tile.Terrain == engine.TerrainForest {
			return
		}
	}
	t.Fatal("live observer lost the pre-dispatch sight of the old forest")
}
