package engine

import "testing"

func TestExploreFogPrefixPreservesSourceWalk(t *testing.T) {
	s := State{Tiles: []Tile{{ID: "a", X: 4, Y: 6}, {ID: "a", X: 3, Y: 7}, {ID: "b", X: 2, Y: 2}}, Fog: []FogObservation{{PlayerID: "other", TileID: "missing"}, {PlayerID: "self", TileID: "a"}, {PlayerID: "self", TileID: "missing"}, {PlayerID: "self", TileID: "b"}}}
	for n := 0; n <= len(s.Fog); n++ {
		part := s
		part.Fog = s.Fog[:n]
		p := newExploreFogPrefix(part, "self")
		for _, xy := range [][2]int{{4, 6}, {3, 7}, {2, 2}, {-1, 0}} {
			want, bad := false, false
			for _, row := range part.Fog {
				if row.PlayerID != "self" {
					continue
				}
				tile, ok := tileByID(part, row.TileID)
				if !ok {
					bad = true
					break
				}
				if tile.X == xy[0] && tile.Y == xy[1] {
					want = true
					break
				}
			}
			got, err := p.explored(xy[0], xy[1])
			if got != want || (err != nil) != bad {
				t.Fatalf("prefix %d %v: got %t %v want %t bad=%t", n, xy, got, err, want, bad)
			}
		}
	}
}
