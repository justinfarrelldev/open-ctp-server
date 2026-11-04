package engine

import "testing"

func TestMovementRouteGeometryIsCommandLocalAndRebuildsReplacedRoot(t *testing.T) {
	s := playerGeometryMovementState(t)
	index := prepareMovementRouteGeometry(s, nil)
	if n := testing.AllocsPerRun(20, func() {
		if prepareMovementRouteGeometry(s, index) != index {
			t.Fatal("same owned command geometry rebuilt")
		}
	}); n != 0 {
		t.Fatal("warm geometry allocates", n)
	}
	changed := s
	changed.Tiles = append([]Tile(nil), s.Tiles...)
	for i, j := 0, len(changed.Tiles)-1; i < j; i, j = i+1, j-1 {
		changed.Tiles[i], changed.Tiles[j] = changed.Tiles[j], changed.Tiles[i]
	}
	rebuilt := prepareMovementRouteGeometry(changed, index)
	if rebuilt == index {
		t.Fatal("new/reordered tile root retained stale handles")
	}
	for n, tile := range changed.Tiles {
		if rebuilt.byID[tile.ID] != n || rebuilt.coordinates[[2]int{tile.X, tile.Y}] != n {
			t.Fatal("replacement geometry rebound incorrectly", tile.ID)
		}
	}
}
