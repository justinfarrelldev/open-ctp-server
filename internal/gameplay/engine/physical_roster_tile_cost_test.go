package engine

import (
	"cmp"
	"fmt"
	"slices"
	"testing"
)

func TestPhysicalRosterSparseTileCost(t *testing.T) {
	small, _ := nativePhysicalWorldState(t)
	appendPhysicalUnit(t, &small, "born", "player-a", small.Tiles[0].ID, 0)
	huge := small
	huge.Tiles = slices.Clone(small.Tiles)
	for i := len(huge.Tiles); i < 9800; i++ {
		huge.Tiles = append(huge.Tiles, Tile{ID: fmt.Sprintf("empty-%05d", i)})
	}
	slices.SortFunc(huge.Tiles, func(a, b Tile) int { return cmp.Compare(a.ID, b.ID) })
	measure := func(s State) int64 {
		if err := validateNativePhysicalOrder(s); err != nil {
			t.Fatal(err)
		}
		return testing.Benchmark(func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if err := validateNativePhysicalOrder(s); err != nil {
					b.Fatal(err)
				}
			}
		}).AllocedBytesPerOp()
	}
	if delta := measure(huge) - measure(small); delta > 32<<10 {
		t.Fatalf("unoccupied tiles added %d bytes to physical validation", delta)
	}
	// Noncanonical input can be unsorted; only an actual missing tile is invalid.
	slices.Reverse(huge.Tiles)
	if err := validateNativePhysicalOrder(huge); err != nil {
		t.Fatal(err)
	}
	for i := range huge.Tiles {
		if huge.Tiles[i].ID == small.Tiles[0].ID {
			huge.Tiles[i].ID = "absent-replacement"
		}
	}
	if err := validateNativePhysicalOrder(huge); err == nil || err.Error() != "invalid physical cell roster key/array/capacity" {
		t.Fatalf("missing physical tile: %v", err)
	}
}
