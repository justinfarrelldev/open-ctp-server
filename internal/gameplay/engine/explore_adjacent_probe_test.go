package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func pricedExploreRoute(t *testing.T, remaining int) *preparedMovementRoute {
	t.Helper()
	g, e := topology.New(topology.Donut, 8, 8)
	if e != nil {
		t.Fatal(e)
	}
	state := State{Topology: &g, Players: []Player{{ID: "p", Controller: ControllerAI}}, Tiles: []Tile{{ID: "origin", Terrain: TerrainPlains}, {ID: "ridge", Terrain: "ridge", X: 7}}, Units: []Unit{{ID: "scout", OwnerID: "p", TileID: "origin", Domain: DomainLand, Movement: remaining, MaxMovement: 3}}}
	rt := &rules.RuntimeRules{Movement: rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Domains: []string{DomainLand}, Cost: 1}, {ID: "ridge", Domains: []string{DomainLand}, Cost: 3}}}}
	p, ok := prepareMovementRoute(state, MovementOrder{PlayerID: "p", UnitID: "scout", UnitIDs: []string{"scout"}, TileID: "origin", TargetX: 7}, rt, nil)
	if !ok {
		t.Fatal("route unavailable")
	}
	p.visible = map[string]bool{"origin": true, "ridge": true}
	return p
}

func TestExploreStepUsesSelectedTerrainAndCurrentAllowance(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, remaining := range []int{1, 3} {
		for _, c := range []context.Context{ctx, context.Background()} {
			p := pricedExploreRoute(t, remaining)
			step, ready, e := nativeSourceExplorePreparedStep(c, p)
			if e != nil || step.ID != "ridge" || ready != (remaining == 3) {
				t.Fatalf("remaining %d: step=%q ready=%v err=%v", remaining, step.ID, ready, e)
			}
		}
	}
}

func TestIndexedExploreNeighborCanProveTheDirectLeg(t *testing.T) {
	p := pricedExploreRoute(t, 3)
	in, _ := p.prepareSearchInputs()
	to := p.state.Tiles[1]
	got := p.directExploreNeighbor(in, to)
	if !got {
		t.Fatal("searched again for a single wrapped visible edge with direction-independent entry cost")
	}
	step, ok := p.search()
	if !ok || step.ID != to.ID {
		t.Fatal("full A* did not take direct edge")
	}
	p.group.pretty = true
	if p.directExploreNeighbor(in, to) {
		t.Fatal("classic directional cost is not covered by this proof")
	}
	p.group.pretty = false
	p.avoidForeignTerritory = true
	to.OwnerID = "enemy"
	if p.directExploreNeighbor(in, to) {
		t.Fatal("passed forbidden territory")
	}
}
