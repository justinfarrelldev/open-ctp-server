package engine

import (
	"reflect"
	"slices"
	"testing"
)

func TestObserverSightOrderedRows(t *testing.T) {
	for _, shape := range []string{"legacy", "flat", "earth"} {
		s := countedSightFixture(shape)
		s.Players = []Player{{ID: "a"}, {ID: "b"}, {ID: "empty"}}
		if shape == "legacy" {
			s.Tiles = append(s.Tiles, Tile{ID: "t-20", X: 99, Y: 2})
		}
		if shape == "earth" {
			s.Wonders = []Wonder{{OwnerID: "a", Effects: []Effect{{Kind: EffectGlobalRadar}}}}
		}
		memory := map[string]int{"t-02": 0, "t-20": 1, "absent": 2}
		s.Units = append(s.Units, Unit{OwnerID: "outsider", TileID: "t-62"})
		batch := FogSightByPlayer(s)
		for _, actor := range []string{"a", "b", "empty", "outsider"} {
			visible, rows := ObserverTileRows(s, actor, memory)
			want := map[string]bool{}
			if actor != "outsider" {
				want = referenceMovementSight(s, actor, true)
			}
			if !reflect.DeepEqual(want, visible) || (actor != "outsider" && !reflect.DeepEqual(want, batch[actor])) {
				t.Fatalf("sight changed: %s %s", shape, actor)
			}
			var expected []int
			for i, tile := range s.Tiles {
				_, known := memory[tile.ID]
				if want[tile.ID] || known {
					expected = append(expected, i)
				}
			}
			if !slices.Equal(rows, expected) {
				t.Fatalf("%s: rows=%v want %v", shape, rows, expected)
			}
		}
	}
}
