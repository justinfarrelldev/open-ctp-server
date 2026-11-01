package rules

import (
	"math"
	"strings"
	"testing"
)

// Source UnitData::ResetMovement: NONE precedes TWO, then raw MaxMovePoints *
// current double HP * independently stored MaxHPr; positive boat bonuses follow.
func TestSourceUnitResetMovementLiteralBranches(t *testing.T) {
	definition := RuntimeUnitDefinition{ID: "UNIT_TEST", NativeMovement: &RuntimeNativeUnitMovement{Version: NativeUnitMovementVersion, UnitID: "UNIT_TEST", SourceSHA256: strings.Repeat("a", 64), SourceIndex: 0, Maximum: 100, MaximumDeclared: true}, NativeHealth: &RuntimeNativeUnitHealth{Version: NativeUnitHealthVersion, UnitID: "UNIT_TEST", SourceSHA256: strings.Repeat("a", 64), SourceIndex: 0, Maximum: 20, MaximumReciprocal: .5, MaximumReciprocalDeclared: true}, Mobility: &RuntimeUnitMobility{Version: OriginalUnitMobilityVersion, Movement: NativeMoveLand}}
	for _, test := range []struct {
		name         string
		none, two    bool
		hp           float64
		mask         NativeMovementMask
		wonder, feat int
		want         float64
	}{
		{name: "raw-reciprocal-not-derived", hp: 1.25, mask: NativeMoveLand, want: 62.5},
		{name: "two-means-two-points-not-two-steps", two: true, hp: .001, mask: NativeMoveLand, want: 2},
		{name: "none-before-two", none: true, two: true, hp: .001, mask: NativeMoveLand, want: 100},
		{name: "sea-bonuses-after-damage", hp: 1.25, mask: NativeMoveSea, wonder: 3, feat: 4, want: 69.5},
		{name: "shallow-is-boat", hp: 1.25, mask: NativeMoveShallowWater, wonder: 3, feat: 4, want: 69.5},
		{name: "positive-only", hp: 1.25, mask: NativeMoveSea, wonder: -7, feat: 4, want: 66.5},
		{name: "land-ignores-boat", hp: 1.25, mask: NativeMoveLand, wonder: 3, feat: 4, want: 62.5},
		{name: "known-zero-health", hp: 0, mask: NativeMoveLand, want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			definition.NativeMovement.LossMoveNone, definition.NativeMovement.LossMoveTwo = test.none, test.two
			definition.Mobility.Movement = test.mask
			got, err := SourceUnitResetMovement(definition, test.hp, test.wonder, test.feat)
			if err != nil || got != test.want {
				t.Fatal(got, err, "want", test.want)
			}
		})
	}
	definition.NativeMovement.LossMoveNone, definition.NativeMovement.LossMoveTwo = false, false
	for _, bad := range []float64{-1, math.NaN(), math.Inf(1), math.MaxFloat64} {
		if _, err := SourceUnitResetMovement(definition, bad, 0, 0); err == nil {
			t.Fatal("unsafe HP product admitted", bad)
		}
	}
	definition.Mobility.Movement = NativeMovementMask(1 << 30)
	if _, err := SourceUnitResetMovement(definition, 1, 0, 0); err == nil {
		t.Fatal("extension movement mask treated as a known nonboat")
	}
	definition.NativeMovement = nil
	if _, err := SourceUnitResetMovement(definition, 1, 0, 0); err == nil {
		t.Fatal("missing raw movement used legacy maximum")
	}
}
