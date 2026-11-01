package engine

import "testing"

// UnitData::Create sets FIRST_MOVE itself. A physical birth must not depend on
// an ordinary caller having pre-populated the compatibility action flag.
func TestNativeMovementGenuineBirthInitializesFirstMove(t *testing.T) {
	state, _ := nativeExactMovementState(t)
	appendNativeHealthUnit(t, &state, "born", "player-a", state.Tiles[0].ID)
	unit, ok := unitByID(state, "born")
	if !ok || unit.FirstMove == nil || !*unit.FirstMove {
		t.Fatal("genuine source constructor omitted FIRST_MOVE", unit)
	}
	first := unit.FirstMove
	clone := cloneStateForNormalization(state)
	*clone.Units[0].FirstMove = false
	if !*first {
		t.Fatal("source birth flag aliases normalized clone")
	}
}
