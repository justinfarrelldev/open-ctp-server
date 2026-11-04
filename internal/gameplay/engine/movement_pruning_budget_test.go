package engine

import "testing"

func TestMovementPruningPreparationRetainsOnlyReferencedCohort(t *testing.T) {
	state := movementPruningFixture(64)
	for n := 0; n < 2048; n++ {
		state.Units = append(state.Units, Unit{ID: string(rune(n + 4096))})
	}
	view := prepareMovementOrderValidator(&state)
	if len(view.units) != 64 || len(view.players) != 1 || len(view.armies) != 0 {
		t.Fatal("preparation retained unrelated world entities", len(view.units), len(view.players), len(view.armies))
	}
	// Read actual current flags through handles, not a cached permission.
	state.Units[0].Asleep = true
	if view.valid(state.MovementOrders[0]) {
		t.Fatal("prepared handles cached a stale validity verdict")
	}
}
