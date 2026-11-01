package engine

import "testing"

func TestNativeUnitMovementFuelBudgetOwnsExactRemainder(t *testing.T) {
	unit := Unit{Movement: 2, Fuel: 100, MaxFuel: 1000, NativeMovement: &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 2.25}}
	after, crashed, err := nativeUnitMoveBudget(unit, 2, 100, false)
	if err != nil || crashed || after.NativeMovement.Current != .25 || after.Movement != 0 || unit.NativeMovement.Current != 2.25 {
		t.Fatal(after, crashed, err)
	}
}

// AI-039: the new shared exact movement profile must not mistake the original
// unconditional foreign-city service assumption for ordinary owner authority.
func TestNativeUnitMovementRefuelUsesOrdinaryOwnerAuthority(t *testing.T) {
	state, rt := nativeExactMovementState(t)
	appendNativeHealthUnit(t, &state, "aircraft", "player-a", state.Tiles[0].ID)
	state.Cities = []City{{ID: "foreign", TileID: state.Tiles[0].ID, OwnerID: "player-b", Population: 1}}
	if allowed, err := nativeUnitCanRefuel(state, state.Units[0], rt); err != nil || allowed {
		t.Fatal("foreign city granted free refuel", allowed, err)
	}
	state.Cities[0].OwnerID = "player-a"
	if allowed, err := nativeUnitCanRefuel(state, state.Units[0], rt); err != nil || !allowed {
		t.Fatal("ordinary own city denied", allowed, err)
	}
}
