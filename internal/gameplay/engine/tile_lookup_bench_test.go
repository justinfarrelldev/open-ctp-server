package engine

import (
	"strconv"
	"testing"
)

func BenchmarkHugeTileByID(b *testing.B) {
	s := State{Tiles: make([]Tile, 9800)}
	for i := range s.Tiles {
		s.Tiles[i] = Tile{ID: "tile-" + strconv.Itoa(i), X: i}
	}
	s.Tiles[len(s.Tiles)-1].ID = s.Tiles[len(s.Tiles)-2].ID
	id := s.Tiles[len(s.Tiles)-1].ID
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tile, ok := tileByID(s, id)
		if !ok || tile.X != len(s.Tiles)-2 {
			b.Fatal(tile, ok)
		}
	}
}
