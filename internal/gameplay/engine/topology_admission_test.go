package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"math"
	"testing"
)

func TestCoordinateAdmissionDenseAndSparse(t *testing.T) {
	grid := topology.Grid{Width: 70, Height: 140, Shape: topology.Earth}
	tiles := make([]Tile, grid.Width*grid.Height)
	for i := range tiles {
		tiles[i].X = i % grid.Width
		tiles[i].Y = i / grid.Width
	}
	tiles[0], tiles[9799] = tiles[9799], tiles[0]
	if n := testing.AllocsPerRun(10, func() {
		if err := validateTileCoordinates(grid, tiles); err != nil {
			t.Fatal(err)
		}
	}); n > 1 {
		t.Fatalf("dense coordinates indexed as map: %v allocations", n)
	}
	for _, g := range []topology.Grid{grid, {Width: math.MaxInt, Height: math.MaxInt, Shape: topology.Flat}} {
		last := tiles[len(tiles)-1]
		tiles[len(tiles)-1] = tiles[0]
		if err := validateTileCoordinates(g, tiles); err == nil || err.Error() != "duplicate tile coordinates" {
			t.Fatalf("duplicate: %v", err)
		}
		tiles[0].X = -1
		if err := validateTileCoordinates(g, tiles); err == nil || err.Error() != "tile outside pinned topology" {
			t.Fatalf("first error: %v", err)
		}
		tiles[0] = tiles[len(tiles)-1]
		tiles[len(tiles)-1] = last
		if err := validateTileCoordinates(g, tiles); err != nil {
			t.Fatal(err)
		}
	}
}

func BenchmarkCoordinateAdmissionHuge(b *testing.B) {
	g := topology.Grid{Width: 70, Height: 140, Shape: topology.Earth}
	ts := make([]Tile, 9800)
	for i := range ts {
		ts[i].X = i / g.Height
		ts[i].Y = i % g.Height
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := validateTileCoordinates(g, ts); err != nil {
			b.Fatal(err)
		}
	}
}
