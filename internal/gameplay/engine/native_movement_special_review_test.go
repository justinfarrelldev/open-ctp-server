package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
)

// Source CanPerformSpecialAction tests FIRST_MOVE before the raw movement
// threshold, and DeductMoveCost clamps the resulting debit to zero.
func TestNativeSpecialMovePreservesSourceFirstMoveException(t *testing.T) {
	runtime := &rules.RuntimeRules{NativeActionContext: &rules.RuntimeNativeActionContext{Version: rules.OriginalNativeActionContextVersion, Floats: map[string]float64{"SPECIAL_ACTION_MOVE_COST": 100}}}
	first := true
	unit := Unit{Movement: 0, FirstMove: &first, NativeMovement: &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: .25}}
	if err := spendSpecialMove(&unit, runtime); err != nil {
		t.Fatal("source first move was rejected", err)
	}
	if unit.NativeMovement.Current != 0 || unit.FirstMove == nil || *unit.FirstMove {
		t.Fatal("source clamped debit/flag not applied", unit)
	}
	first = false
	unit = Unit{Movement: 0, FirstMove: &first, NativeMovement: &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: .25}}
	before := unit
	if err := spendSpecialMove(&unit, runtime); err == nil {
		t.Fatal("spent first-move exception admitted")
	}
	if !reflect.DeepEqual(before, unit) {
		t.Fatal("rejected source debit mutated input")
	}
}
