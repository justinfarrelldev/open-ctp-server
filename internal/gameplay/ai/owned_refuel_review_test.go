package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestOwnedRefuelMissionRejectsGeometricButFuelImpossibleRouteAndLostFacility(t *testing.T) {
	input := ownedRefuelFixture()
	input.Projection.Units[0].Fuel.Remaining = 100
	begin, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil || !begin.Known || begin.Mission == nil {
		t.Fatal("native geometric fallback selection was not retained")
	}
	step, err := NextOwnedRefuelCommand(context.Background(), input, *begin.Mission)
	if err != nil || !step.Known || step.Status != retail.TaskFailed || step.Command != nil {
		t.Fatal("geometric fallback granted a fuel-impossible refuel move")
	}
	input = ownedRefuelFixture()
	begin, err = BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil {
		t.Fatal(err)
	}
	input.Projection.Installations = nil
	input.Projection.Revision++
	step, err = NextOwnedRefuelCommand(context.Background(), input, *begin.Mission)
	if err != nil || !step.Known || step.Status != retail.TaskFailed || step.Command != nil {
		t.Fatal("lost current owned facility became a stale refuel move/completion")
	}
}
func TestPreparedRefuelFrameRejectsMismatchedFuelRoster(t *testing.T) {
	input := ownedTransportFixture()
	frame, err := prepareOwnedResourceFrame(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	fuel, err := observeOwnedArmyFuel(context.Background(), frame)
	if err != nil {
		t.Fatal(err)
	}
	fuel.Armies[0], fuel.Armies[1] = fuel.Armies[1], fuel.Armies[0]
	if _, err := newObservedRefuelPlannerWithFuel(context.Background(), input.Projection, frame, fuel); err == nil {
		t.Fatal("prepared fuel slice silently paired facts from a different owned agent")
	}
}
func TestOwnedRefuelMissionCancellationAndCallerOwnership(t *testing.T) {
	input := ownedRefuelFixture()
	begin, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := PrepareOwnedRefuelCheckpoint(context.Background(), input, begin.Mission)
	if err != nil {
		t.Fatal(err)
	}
	begin.Mission.UnitIDs[0] = "foreign"
	input.Work = &saved.Next
	mission, err := OwnedRefuelFromWork(context.Background(), input)
	if err != nil || mission.UnitIDs[0] != "a" {
		t.Fatal("caller mutated prepared actor-private mission bytes")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if step, err := NextOwnedRefuelCommand(cancelled, input, *mission); err == nil || step.Command != nil || step.Known {
		t.Fatal("canceled mission returned actionable work")
	}
}
