package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedRallyRealProjectionIgnoresHiddenEnemyPrivateArmyChanges(t *testing.T) {
	state := ownedCarrierTaskState(t)
	projection, err := visibility.Project(state, "own")
	if err != nil {
		t.Fatal(err)
	}
	before, err := ObserveOwnedRally(context.Background(), projection, []string{"army:flight", "army:deck"})
	if err != nil {
		t.Fatal(err)
	}
	for index := range state.Units {
		if state.Units[index].OwnerID == "enemy" {
			state.Units[index].Health = 3
			state.Units[index].Movement = 0
			state.Units[index].Fuel = 999
			state.Units[index].MaxFuel = 1000
			state.Units[index].Attack = 999
			state.Units[index].CargoCapacity = 900
		}
	}
	projection, err = visibility.Project(state, "own")
	if err != nil {
		t.Fatal(err)
	}
	after, err := ObserveOwnedRally(context.Background(), projection, []string{"army:flight", "army:deck"})
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("hidden enemy private strength/fuel/readiness/capacity changed current own rally decisions/work")
	}
}
