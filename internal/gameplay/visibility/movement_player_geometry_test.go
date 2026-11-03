package visibility

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestPlayerWrappedRouteAndCheaperTerrainRespectPrimaryCosts(t *testing.T) {
	p := Projection{World: &WorldProjection{Width: 9, Height: 3, WrapX: true}, Rules: &RulesProjection{Movement: &rules.RuntimeMovement{RetailMovementVersion: 1}}, Units: []UnitProjection{{ID: "u", OwnerID: "a", TileID: "1,1", Domain: engine.DomainLand, Movement: 10, MaxMovement: 10}}}
	for x := 0; x < 9; x++ {
		for y := 0; y < 3; y++ {
			p.Tiles = append(p.Tiles, TileProjection{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Planning: &TilePlanning{Cost: 1, Accessible: true, Domains: []string{engine.DomainLand}}})
		}
	}
	path, err := Plan(p, "u", "7,1")
	if err != nil || fmt.Sprint(path) != "[0,1 8,1 7,1]" {
		t.Fatal("wrapped normalized steps wandered", path, err)
	}
	// A shape tie MUST NOT outweigh actually cheaper terrain. The direct west
	// route now has an expensive middle cell; a legal detour is appropriate.
	for i := range p.Tiles {
		if p.Tiles[i].ID == "8,1" {
			p.Tiles[i].Planning.Cost = 8
		}
	}
	path, err = Plan(p, "u", "7,1")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range path {
		if id == "8,1" {
			t.Fatal("human shape preference overrode cheaper real routing cost", path)
		}
	}
}

func TestPlayerVisibleRoutesDoNotZigzagOnEqualTerrain(t *testing.T) {
	for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {-1, 1}, {1, -1}, {1, 1}} {
		t.Run(fmt.Sprint(delta), func(t *testing.T) {
			p := Projection{Rules: &RulesProjection{Movement: &rules.RuntimeMovement{RetailMovementVersion: 1}}, Units: []UnitProjection{{ID: "u", OwnerID: "a", TileID: "4,4", Domain: engine.DomainLand, Movement: 3, MaxMovement: 3}}}
			for x := 0; x < 9; x++ {
				for y := 0; y < 9; y++ {
					p.Tiles = append(p.Tiles, TileProjection{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Planning: &TilePlanning{Cost: 1, Accessible: true, Domains: []string{engine.DomainLand}}})
				}
			}
			target := fmt.Sprintf("%d,%d", 4+3*delta[0], 4+3*delta[1])
			path, err := Plan(p, "u", target)
			if err != nil || len(path) != 3 {
				t.Fatal("player route unavailable/wrong length", path, err)
			}
			for step, id := range path {
				want := fmt.Sprintf("%d,%d", 4+(step+1)*delta[0], 4+(step+1)*delta[1])
				if id != want {
					t.Fatal("equal-terrain player route wanders instead of following direct line", path, want)
				}
			}
		})
	}
}
