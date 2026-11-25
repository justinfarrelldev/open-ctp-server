package engine

import (
	"reflect"
	"testing"
)

func TestMovementRouteVisibleNodesMatchOrderedSelection(t *testing.T) {
	for _, aliases := range []bool{false, true} {
		s := State{Tiles: []Tile{{ID: "a", X: 1}, {ID: "b", X: 2}, {ID: "dark", X: 3}, {ID: "hidden", X: 4}, {ID: "far", X: 5}, {ID: "other", X: 6}}}
		if aliases {
			s.Tiles = append(s.Tiles, Tile{ID: "a", X: 5}, Tile{ID: "b", X: 1})
		}
		g := prepareMovementRouteGeometry(s, nil)
		p := preparedMovementRoute{state: s, visible: map[string]bool{"a": true, "b": true, "dark": false, "absent": true}, spatial: &movementSpatialIndex{geometry: g, byID: g.byID, legacy: g.ambiguous}}
		for _, x := range []int{1, 2, 3, 4, 5, 7} {
			p.order.TargetX = x
			want := map[string]Tile{}
			id := ""
			for _, tile := range s.Tiles {
				if p.visible[tile.ID] {
					want[tile.ID] = tile
					if tile.X == x {
						id = tile.ID
					}
				}
			}
			got, target := p.visibleRouteNodes()
			if !reflect.DeepEqual(got, want) || target != id {
				t.Fatalf("aliases=%v target=%d: %v %q, want %v %q", aliases, x, got, target, want, id)
			}
		}
	}
}
