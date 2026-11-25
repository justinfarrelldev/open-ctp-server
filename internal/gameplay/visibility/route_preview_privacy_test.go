package visibility

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestRoutePreviewHiddenTerrainOccupantsAndStatsCannotChangeKnownPrefix(t *testing.T) {
	s := routeNavigationState(t)
	s.Tiles = nil
	s.Units[0].VisibilityRange = 1
	for y := 0; y < 3; y++ {
		for x := 0; x < 10; x++ {
			s.Tiles = append(s.Tiles, engine.Tile{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Terrain: engine.TerrainPlains, Open: true})
		}
	}
	s.Units = append(s.Units, engine.Unit{ID: "PRIVATE-one", TypeID: "walker", OwnerID: "b", TileID: "8,2", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10})
	observe := func(s engine.State) *UnitRoutePreview {
		t.Helper()
		nav, err := ProjectRouteNavigation(context.Background(), s, "a")
		if err != nil {
			t.Fatal(err)
		}
		q := RoutePreviewRequest{UnitID: "u", TargetX: 8, TargetY: 1, ExpectedRevision: s.Revision, ContentHash: s.Rules.ContentHash}
		result, err := PreviewMovementRoute(context.Background(), nav, q)
		if err != nil {
			t.Fatal(err)
		}
		authorized := map[string]bool{}
		for _, tile := range nav.Tiles {
			authorized[tile.ID] = !tile.Stale && tile.Planning != nil
		}
		for _, leg := range result.Legs {
			if !authorized[leg.TileID] {
				t.Fatal("preview crossed actual viewer-authorized frontier", leg)
			}
		}
		return result
	}
	before := observe(s)
	if before.Status != "partial" || len(before.Legs) == 0 {
		t.Fatal("fixture needs actual authorized frontier", before)
	}
	for i := range s.Tiles {
		if s.Tiles[i].X >= 4 {
			s.Tiles[i].Terrain = engine.TerrainOcean
			s.Tiles[i].Open = false
		}
	}
	s.Units[1].ID = "PRIVATE-two"
	s.Units[1].Attack = 999999
	s.Units[1].ZOC = true
	s.Units[1].Movement = 200
	s.Units[1].MaxMovement = 200
	after := observe(s)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("hidden current world changed viewer-safe route prefix", before, after)
	}
}
