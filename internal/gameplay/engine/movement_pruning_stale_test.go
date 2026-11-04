package engine

import (
	"fmt"
	"reflect"
	"testing"
)

func TestMovementPruningStillStopsCanonicalStaleOrders(t *testing.T) {
	state := fixtureState()
	for n := 0; n < 192; n++ {
		id := fmt.Sprint("absent-", n)
		state.MovementOrders = append(state.MovementOrders, MovementOrder{UnitID: id, UnitIDs: []string{id}, PlayerID: "player-a", CommandID: id, TileID: "absent"})
	}
	admitted, err := canonicalClone(state)
	if err != nil {
		t.Fatal("wire-valid physically stale orders must still admit", err)
	}
	expected := clonePruningFixture(admitted)
	actual := clonePruningFixture(admitted)
	frozenPruneMovementOrders(&expected)
	pruneMovementOrders(&actual)
	if len(actual.MovementOrders) != 0 || len(actual.Notifications) == 0 || !reflect.DeepEqual(actual, expected) {
		t.Fatal("stale pruning or stable bounded stop notifications changed")
	}
}
