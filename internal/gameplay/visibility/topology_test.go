package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestWrappedProjectionAndPlanning(t *testing.T) {
	for _, shape := range []string{"earth", "donut", "flat"} {
		t.Run(shape, func(t *testing.T) {
			grid, _ := topology.New(shape, 8, 6)
			w := worldProjection(engine.State{Topology: &grid, Tiles: []engine.Tile{{ID: "a"}, {ID: "b", X: 7, Y: 5}}})
			if w.WrapX != (shape != "flat") || w.WrapY != (shape == "donut") {
				t.Fatalf("world %+v", w)
			}
			p := Projection{World: w, Units: []UnitProjection{{ID: "u", OwnerID: "a", TileID: "a", Domain: "land", Movement: 1, MaxMovement: 1}}, Tiles: []TileProjection{{ID: "a", X: 0, Y: 0, Planning: &TilePlanning{Cost: 1, Accessible: true, Domains: []string{"land"}}}, {ID: "b", X: 7, Y: 0, Planning: &TilePlanning{Cost: 1, Accessible: true, Domains: []string{"land"}}}}}
			path, err := Plan(p, "u", "b")
			if shape == "flat" {
				if err == nil {
					t.Fatal("flat seam traversed")
				}
			} else if err != nil || len(path) != 1 || path[0] != "b" {
				t.Fatalf("path %v err %v", path, err)
			}
		})
	}
}
