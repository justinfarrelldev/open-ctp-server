package engine

import (
	"fmt"
	"testing"
)

func BenchmarkPhysicalTileMembership(b *testing.B) {
	tiles := make([]Tile, 9800)
	for i := range tiles {
		tiles[i].ID = fmt.Sprintf("tile-%05d", i)
	}
	for _, stride := range []int{1, 450} {
		b.Run(fmt.Sprintf("stride-%d", stride), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				m := physicalRosterTiles(tiles, (len(tiles)+stride-1)/stride)
				for j := 0; j < len(tiles); j += stride {
					if !m.has(tiles[j].ID) {
						b.Fatal("missing tile")
					}
				}
			}
		})
	}
}
func BenchmarkCapturedPhysicalOrder(b *testing.B) {
	s := capturedBatchState(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := validateNativePhysicalOrder(s); err != nil {
			b.Fatal(err)
		}
	}
}
