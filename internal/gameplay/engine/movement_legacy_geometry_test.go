package engine

import "testing"

// Compatibility oracle: the pre-geometry-correction classic route selector.
// This is historical Go policy, not a correction to released CTP2 coordinates.
func TestClassicRouteCostPreservesPinnedHumanChoicesWithoutChangingRetailCorrection(t *testing.T) {
	for _, test := range []struct {
		to     Tile
		legacy int
	}{
		{Tile{X: 0, Y: 1}, 95},
		{Tile{X: 1, Y: -1}, 95},
		{Tile{X: -1, Y: 1}, 95},
		{Tile{X: 1, Y: 0}, 100},
		{Tile{X: -1, Y: 0}, 100},
		{Tile{X: 1, Y: 1}, 100},
	} {
		if got := MovementRouteCostForVersion(0, Tile{}, test.to, 1, 1, false, true); got != test.legacy {
			t.Fatalf("classic direction %+v cost=%d want=%d", test.to, got, test.legacy)
		}
		if got := MovementRouteCostForVersion(1, Tile{}, test.to, 1, 1, false, true); got != 100 {
			t.Fatalf("retail correction regressed: direction %+v cost=%d", test.to, got)
		}
		for _, version := range []int{0, 1} {
			if got := MovementRouteCostForVersion(version, Tile{}, test.to, 1, 1, false, false); got != 100 {
				t.Fatalf("version%d changed robot routing cost: %d", version, got)
			}
		}
		if got := MovementRoutePreferenceForVersion(0, Tile{}, test.to, true); got != 0 {
			t.Fatalf("classic pin acquired new secondary preference: %d", got)
		}
	}
}
