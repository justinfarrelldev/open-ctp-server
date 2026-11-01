package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"testing"
)

// Diplomat::TargetNuclearAttack uses the raw DB maximum divided by air cost,
// subtracts five, then assigns to sint32. It does not use effective boat bonuses
// or the current movement budget/display mirror.
func TestNativeNuclearRangeUsesRawSourceMaximum(t *testing.T) {
	runtime := &rules.RuntimeRules{NativeUnitMovementVersion: rules.NativeUnitMovementVersion}
	definition := rules.RuntimeUnitDefinition{ID: "MISSILE", Movement: 1000, NativeMovement: &rules.RuntimeNativeUnitMovement{Version: rules.NativeUnitMovementVersion, UnitID: "MISSILE", Maximum: 699.99}}
	radius, err := nativeNuclearSourceRange(runtime, definition)
	if err != nil || radius != 1 {
		t.Fatal(radius, err)
	}
	definition.NativeMovement.Maximum = 700
	radius, err = nativeNuclearSourceRange(runtime, definition)
	if err != nil || radius != 2 {
		t.Fatal(radius, err)
	}
	runtime.NativeUnitMovementVersion = ""
	radius, err = nativeNuclearSourceRange(runtime, definition)
	if err != nil || radius != 5 {
		t.Fatal("legacy static rule changed", radius, err)
	}
	definition.Movement = math.MaxInt32 + 100
	radius, err = nativeNuclearSourceRange(runtime, definition)
	if err != nil || radius != definition.Movement/100-5 {
		t.Fatal("legacy admitted large integer static rule changed", radius, err)
	}
	runtime.NativeUnitMovementVersion = rules.NativeUnitMovementVersion
	for _, maximum := range []float64{0, 499.99, -1, math.NaN(), math.Inf(1), math.MaxFloat64} {
		definition.NativeMovement.Maximum = maximum
		if _, err := nativeNuclearSourceRange(runtime, definition); err == nil {
			t.Fatal("invalid/nonpositive source radius admitted", maximum)
		}
	}
	definition.NativeMovement = nil
	if _, err := nativeNuclearSourceRange(runtime, definition); err == nil {
		t.Fatal("missing source maximum became legacy range")
	}
}
