package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestNativeExplorationGainCountsEachWrappedCellOnce(t *testing.T) {
	grid, err := topology.New(topology.Donut, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	s := State{Topology: &grid, Tiles: []Tile{{ID: "origin"}, {ID: "seen", X: 1}, {ID: "south", Y: 1}, {ID: "corner", X: 1, Y: 1}}}
	index := prepareMovementSpatialIndex(s, "own", nil)
	got := nativeExplorationGain(s, index, s.Tiles[0], map[string]bool{"seen": true}, 2)
	if got != 3 {
		t.Fatalf("wrapped gain=%d, want 3 distinct cells", got)
	}
}

func TestNativeExplorationIndexedGainMatchesSparseScan(t *testing.T) {
	grid, err := topology.New(topology.Donut, 12, 9)
	if err != nil {
		t.Fatal(err)
	}
	s := State{Topology: &grid}
	explored := make(map[string]bool)
	for x := 0; x < grid.Width; x++ {
		for y := 0; y < grid.Height; y++ {
			if (x+y)%5 == 4 {
				continue
			}
			id := fmt.Sprintf("%d,%d", x, y)
			s.Tiles = append(s.Tiles, Tile{ID: id, X: x, Y: y})
			explored[id] = (x+y)%3 == 1
		}
	}
	index := prepareMovementSpatialIndex(s, "own", nil)
	for _, candidate := range s.Tiles {
		want := nativeExplorationGain(s, nil, candidate, explored, 3)
		if got := nativeExplorationGain(s, index, candidate, explored, 3); got != want {
			t.Fatalf("candidate %s: indexed gain=%d, scan=%d", candidate.ID, got, want)
		}
	}
}
