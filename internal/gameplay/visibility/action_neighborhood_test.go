package visibility

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestActionNeighborhoodOnlyActualNeighborsInOriginalProjectionOrder(t *testing.T) {
	for _, shape := range []string{"", topology.Flat, topology.Earth, topology.Donut} {
		for _, size := range [][2]int{{1, 1}, {1, 3}, {2, 2}, {7, 5}} {
			t.Run(fmt.Sprint(shape, size), func(t *testing.T) {
				p := navigationFixture(size[0], size[1])
				if shape != "" {
					p.World = &WorldProjection{MapShape: shape, Width: size[0], Height: size[1], WrapX: shape != topology.Flat, WrapY: shape == topology.Donut}
				}
				for i, j := 0, len(p.Tiles)-1; i < j; i, j = i+1, j-1 {
					p.Tiles[i], p.Tiles[j] = p.Tiles[j], p.Tiles[i]
				}
				index := prepareActionNeighborhood(p)
				for _, from := range p.Tiles {
					for _, center := range []bool{false, true} {
						want := []TileProjection{}
						for _, to := range p.Tiles {
							if p.adjacent(from, to) || center && from.ID == to.ID {
								want = append(want, to)
							}
						}
						got := index.neighbors(p, from, center)
						if !reflect.DeepEqual(got, want) {
							t.Fatal("neighbor enumeration changed order/self/wrap", from.ID, center, got, want)
						}
					}
				}
			})
		}
	}
}
func referenceMoveActionsFullScan(p Projection, tiles map[string]TileProjection, u UnitProjection) []ActionProjection {
	if u.TileID == "" || u.Domain == "" {
		return nil
	}
	from, known := tiles[u.TileID]
	if !known {
		return nil
	}
	occupied := map[string]bool{}
	for _, other := range p.Units {
		if other.OwnerID != u.OwnerID && other.TileID != "" {
			occupied[other.TileID] = true
		}
	}
	result := []ActionProjection{}
	for _, to := range p.Tiles {
		if to.Stale || to.ID == u.TileID || to.Planning == nil || !to.Planning.Accessible || !projectedStepAffordable(p, u, to.Planning.Cost, nil) || !projectedCanEnter(p, u, to) || occupied[to.ID] || !p.adjacent(from, to) {
			continue
		}
		result = append(result, action("move-unit", "move", u.ID, to.ID, map[string]any{"unit_id": u.ID, "path": []string{to.ID}}, []string{"unit_id", "path"}))
	}
	return result
}
func TestIndexedMoveActionsKeepExactPayloadOrderAffordabilityAndKnownOccupancy(t *testing.T) {
	p := navigationFixture(7, 5)
	p.World = &WorldProjection{MapShape: topology.Earth, Width: 7, Height: 5, WrapX: true}
	p.Units = []UnitProjection{{ID: "own", OwnerID: "a", TileID: p.Tiles[0].ID, Domain: "land", Movement: 200}, {ID: "other", OwnerID: "b", TileID: p.Tiles[len(p.Tiles)-1].ID}}
	for n := range p.Tiles {
		if n%4 == 1 {
			p.Tiles[n].Stale = true
		}
		if n%5 == 3 {
			p.Tiles[n].Planning.Cost = 300
		}
	}
	tiles := projectedTiles(p)
	want := referenceMoveActionsFullScan(p, tiles, p.Units[0])
	if len(want) == 0 {
		t.Fatal("fixture does not exercise positive move payloads")
	}
	got := moveActions(p, tiles, p.Units[0], prepareActionNeighborhood(p))
	if !reflect.DeepEqual(got, want) {
		t.Fatal("indexed action bytes/order/eligibility differ", got, want)
	}
}
