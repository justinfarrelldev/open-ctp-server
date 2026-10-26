package topology

import "testing"

func TestShapes(t *testing.T) {
	for _, tc := range []struct {
		shape string
		x, y  bool
	}{{"earth", true, false}, {"donut", true, true}, {"flat", false, false}} {
		t.Run(tc.shape, func(t *testing.T) {
			g, err := New(tc.shape, 8, 6)
			if err != nil {
				t.Fatal(err)
			}
			x, y, ok := g.Normalize(-1, 2)
			if ok != tc.x || ok && (x != 7 || y != 2) {
				t.Fatalf("horizontal: %d %d %v", x, y, ok)
			}
			x, y, ok = g.Normalize(1, 6)
			if ok != tc.y || ok && (x != 1 || y != 0) {
				t.Fatalf("vertical: %d %d %v", x, y, ok)
			}
			dx, dy := g.Delta(0, 0, 7, 5)
			wantX, wantY := 7, 5
			if tc.x {
				wantX = -1
			}
			if tc.y {
				wantY = -1
			}
			if dx != wantX || dy != wantY {
				t.Fatalf("delta %d,%d", dx, dy)
			}
		})
	}
	if _, err := New("earth-map", 8, 6); err == nil {
		t.Fatal("invalid shape accepted")
	}
	if _, err := New("donut", 0, 6); err == nil {
		t.Fatal("invalid extent accepted")
	}
}

func TestSmallWorldNeighbors(t *testing.T) {
	g, _ := New("donut", 1, 2)
	got := g.Neighbors(0, 0, false)
	if len(got) != 1 || got[0] != [2]int{0, 1} {
		t.Fatalf("duplicate/self neighbors: %v", got)
	}
}

func TestWrappedOffsets(t *testing.T) {
	g, _ := New("donut", 8, 6)
	x, y, ok := g.Normalize(-17, 19)
	if !ok || x != 7 || y != 1 {
		t.Fatalf("%d %d %v", x, y, ok)
	}
	// Exact half-axis ties preserve direction, ensuring antisymmetric deltas.
	dx, _ := g.Delta(0, 0, 4, 0)
	back, _ := g.Delta(4, 0, 0, 0)
	if dx != 4 || back != -4 {
		t.Fatalf("tie %d %d", dx, back)
	}
}
