package engine

import (
	"context"
	"math"
	"testing"
)

func TestNativeNuclearFlightBudgetRejectsUnknownExactMovement(t *testing.T) {
	state := nativeNuclearState(t)
	frame, err := PrepareNativeNuclearAttack(context.Background(), state, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	unit := state.Units[0]
	unit.NativeMovement = &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 300.25}
	if !frame.flightBudgets([]Unit{unit}, unit.ID, []string{"t1"}, map[string]int{"t1": 100}) {
		t.Fatal("known exact flight budget rejected")
	}
	if unit.NativeMovement.Current != 300.25 {
		t.Fatal("pure nuclear budget debited caller's resource")
	}
	for _, movement := range []NativeUnitMovement{{Version: "borrowed", Current: 300}, {Version: NativeUnitMovementVersion, Current: math.NaN()}, {Version: NativeUnitMovementVersion, Current: -1}} {
		unit := state.Units[0]
		unit.NativeMovement = &movement
		// The compatibility integer is positive; it must not authorize a selected,
		// malformed exact resource through this low-level budget reader.
		if frame.flightBudgets([]Unit{unit}, unit.ID, []string{"t1"}, map[string]int{"t1": 100}) {
			t.Fatal("integer mirror authorized unknown exact movement", movement)
		}
	}
}
