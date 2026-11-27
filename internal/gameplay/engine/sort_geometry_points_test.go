package engine

import (
	"math"
	"slices"
	"testing"
)

func TestSortGeometryPointsRoundTrip(t *testing.T) {
	// Use the input rows as the oracle, not JSON (which repairs invalid UTF-8)
	// or another reader that obtains its points from the same packed record.
	checkOwned := func(t *testing.T, want []nativeHumanSortPoint) sortGeometryPoints {
		t.Helper()
		input := slices.Clone(want)
		g := packSortGeometryPoints(input)
		clear(input)
		if got := g.len(); got != len(want) {
			t.Fatalf("packed %d points; want %d", got, len(want))
		}
		for i, row := range want {
			if got := g.point(i); got != row {
				t.Errorf("point(%d) = (%q, %d, %d); want (%q, %d, %d)", i, got.ID, got.X, got.Y, row.ID, row.X, row.Y)
			}
		}
		return g
	}
	t.Run("indexed", func(t *testing.T) {
		points := []nativeHumanSortPoint{{"河岸", 2, math.MaxInt}, {"a-long", math.MaxInt, 1}, {"a", 0, 0}}
		g := checkOwned(t, points)
		if g.validPrefix != len(points) {
			t.Fatalf("valid prefix = %d; want %d", g.validPrefix, len(points))
		}
		for i, row := range points {
			if got, ok := g.index(row.ID); !ok || got != i {
				t.Errorf("index(%q) = (%d, %t); want (%d, true)", row.ID, got, ok, i)
			}
		}
		for _, absent := range []string{"", "a-lon", "河岸沿い"} {
			if i, ok := g.index(absent); ok {
				t.Errorf("index(%q) returned nonmember at %d", absent, i)
			}
		}
	})
	t.Run("malformed suffix", func(t *testing.T) {
		g := checkOwned(t, []nativeHumanSortPoint{
			{"河岸", 2, 0}, {"a", 0, 0}, {"a\xe2\x82", 1, 0},
			{"long\xf0\x9f\x92", math.MinInt, math.MaxInt}, {"\xfe", math.MaxInt, math.MinInt},
		})
		if got := g.prefixInBounds(5, 1); got != 2 {
			t.Errorf("in-bounds prefix = %d; want 2", got)
		}
	})
}
