package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"slices"
	"testing"
)

func TestExploreAdjacentHandlesMatchVisibleScanInStoredOrder(t *testing.T) {
	for _, size := range []int{1, 2, 8, 99} {
		grid, e := topology.New(topology.Donut, size, size)
		if e != nil {
			t.Fatal(e)
		}
		state := State{Topology: &grid}
		visible := map[string]bool{}
		for i := size*size - 1; i >= 0; i-- {
			if i%11 == 9 {
				continue
			}
			id := fmt.Sprint(i)
			state.Tiles = append(state.Tiles, Tile{ID: id, X: i % size, Y: i / size})
			visible[id] = i%4 != 1
		}
		r := preparedMovementRoute{state: state, visible: visible, spatial: prepareMovementSpatialIndex(state, "own", nil)}
		origin := state.Tiles[len(state.Tiles)-1]
		var expected []int
		for i, tile := range state.Tiles {
			if visible[tile.ID] && state.adjacent(origin, tile) {
				expected = append(expected, i)
			}
		}
		var handles [8]int
		got, ok := r.visibleAdjacentHandles(context.Background(), origin, &handles)
		if !ok || !slices.Equal(got, expected) {
			t.Fatalf("size %d: got %v, want %v", size, got, expected)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, ok = r.visibleAdjacentHandles(ctx, origin, &handles); ok {
			t.Fatal("cancellable scan discarded checkpoints")
		}
	}
}
