package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedTransportRejectsReboundTargetResourceInsteadOfCommandingOtherGroup(t *testing.T) {
	input := ownedTransportFixture()
	decision, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil {
		t.Fatal(err)
	}
	changed := *decision.Reservation
	changed.TargetAgentID = "unit:unrelated"
	if _, err := NextOwnedTransportCommand(context.Background(), input, changed); err == nil {
		t.Fatal("unit-target task handle did not match the actual reserved carrier IDs")
	}
	input.Projection.Units[2].ArmyID = "other-deck"
	step, err := NextOwnedTransportCommand(context.Background(), input, *decision.Reservation)
	if err != nil || !step.Known || step.Status != retail.TaskFailed || step.Command != nil {
		t.Fatal("carrier regrouped into a different task resource but reservation commandeered it")
	}
}
func TestOwnedTransportRevalidatesAllPendingCapacityBeforeDetachingPassengers(t *testing.T) {
	input := ownedTransportFixture()
	decision, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil {
		t.Fatal(err)
	}
	input.Projection.Units = append(input.Projection.Units, visibility.UnitProjection{ID: "other-load", TypeID: "plane", OwnerID: "own", TransportID: "small-deck", Health: 10})
	step, err := NextOwnedTransportCommand(context.Background(), input, *decision.Reservation)
	if err != nil || !step.Known || step.Status != retail.TaskFailed || step.Command != nil {
		t.Fatal("late reserved-slot loss detached a passenger before detecting incomplete task capacity")
	}
	input = ownedTransportFixture()
	input.Projection.PlanningStatus = visibility.PlanningStatusQueued
	step, err = NextOwnedTransportCommand(context.Background(), input, *decision.Reservation)
	if err != nil || !step.Known || step.Status != retail.TaskAlreadyMoved || step.Command != nil {
		t.Fatal("accepted queued transport action submitted twice before resolution")
	}
}
