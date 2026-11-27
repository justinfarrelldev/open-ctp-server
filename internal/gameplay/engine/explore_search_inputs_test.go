package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"reflect"
	"strconv"
	"testing"
)

func TestExploreCandidatesReuseOnlyThisVisibleCostTable(t *testing.T) {
	grid, err := topology.New(topology.Donut, 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	s := State{Topology: &grid, Units: []Unit{{ID: "u", OwnerID: "own", TileID: "0", Domain: DomainLand, Movement: 1, MaxMovement: 1}}}
	for i := 0; i < 256; i++ {
		s.Tiles = append(s.Tiles, Tile{ID: strconv.Itoa(i), X: i % 16, Y: i / 16, Terrain: TerrainPlains})
	}
	r := &rules.RuntimeRules{Movement: rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Domains: []string{DomainLand}, Cost: 1}}}}
	order := MovementOrder{PlayerID: "own", UnitID: "u", UnitIDs: []string{"u"}, TileID: "0", TargetX: 1}
	route, ok := prepareMovementRoute(s, order, r, nil)
	if !ok {
		t.Fatal("missing route")
	}
	route.visible = map[string]bool{"0": true, "1": true, "16": true, "17": true}
	root, _ := route.prepareSearchInputs()
	if _, ok := root.costs["2"]; ok {
		t.Fatal("hidden cost in candidate search")
	}
	for _, id := range []string{"1", "16", "17"} {
		tile, _ := tileByID(s, id)
		p := *route
		p.order.TargetX, p.order.TargetY = tile.X, tile.Y
		cold, known := p.search()
		path := p.path
		got, ready := p.searchWithInputs(root, id)
		if !known || !ready || cold.ID != got.ID || !reflect.DeepEqual(path, p.path) {
			t.Fatalf("wrong path for %s: %v/%v %v/%v", id, cold.ID, known, got.ID, ready)
		}
	}
	// Full exploration selection versus the borrowed-context row scan, including
	// a hidden destination, not just agreement on one A* leg.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	route.order.TargetX, route.order.TargetY = 5, 5
	step, known, e := nativeSourceExplorePreparedStep(ctx, route)
	got, ok, e2 := nativeSourceExplorePreparedStep(context.Background(), route)
	if e != nil || e2 != nil || !known || !ok || got.ID != step.ID {
		t.Fatalf("explore: %q/%v/%v versus %q/%v/%v", step.ID, known, e, got.ID, ok, e2)
	}
}
