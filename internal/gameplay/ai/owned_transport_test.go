package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func ownedTransportFixture() ControllerInput {
	p := refuelProjectionFixture()
	medium := p.Rules.Units[0]
	medium.ID = "medium"
	medium.Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveAir, Sizes: rules.NativeSizeMedium}
	smallDeck := p.Rules.Units[1]
	smallDeck.ID = "small-deck"
	smallDeck.TransportCapacity = 1
	smallDeck.Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveSea, Sizes: rules.NativeSizeLarge, Carry: rules.NativeCarrySmallAir}
	p.Rules.Units[1].TransportCapacity = 1
	p.Rules.Units = append(p.Rules.Units, medium, smallDeck)
	p.Rules.ContentHash = strings.Repeat("a", 64)
	p.Units = []visibility.UnitProjection{{ID: "medium", TypeID: "medium", OwnerID: "own", ArmyID: "flight", TileID: "home", Health: 10, Fuel: &visibility.UnitFuelProjection{Remaining: 2000, Maximum: 2000}}, {ID: "small", TypeID: "plane", OwnerID: "own", ArmyID: "flight", TileID: "home", Health: 10, Fuel: &visibility.UnitFuelProjection{Remaining: 2000, Maximum: 2000}}, {ID: "flex", TypeID: "carrier", OwnerID: "own", ArmyID: "deck", TileID: "home", Health: 10, CargoCapacity: 1}, {ID: "small-deck", TypeID: "small-deck", OwnerID: "own", ArmyID: "deck", TileID: "home", Health: 10, CargoCapacity: 1}}
	return ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: p.Rules.ContentHash, CatalogHash: strings.Repeat("b", 64), Projection: p}
}

// NumUnitsCanMoveIntoThisTransport forward qualification must execute the same
// reservations, not MoveIntoTransport's unsafe reversed order/false success
// (AI-038). Medium uses flexible slot; Small uses Small-only slot.
func TestOwnedTransportReservesNativeOrderAndEmitsOnlyOrdinaryLeaveThenEmbark(t *testing.T) {
	input := ownedTransportFixture()
	decision, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil || !decision.Known || decision.Reservation == nil {
		t.Fatalf("owned source reservation=%+v %v", decision, err)
	}
	plan := decision.Reservation
	if len(plan.Assignments) != 2 || plan.Assignments[0].UnitID != "medium" || plan.Assignments[0].TransportID != "flex" || plan.Assignments[1].UnitID != "small" || plan.Assignments[1].TransportID != "small-deck" {
		t.Fatal("source first-fit reservation identities/order changed")
	}
	step, err := NextOwnedTransportCommand(context.Background(), input, *plan)
	if err != nil || !step.Known || step.Status != retail.TaskInProgress || step.Command == nil || step.Command.Type != engine.CommandArmyLeave {
		t.Fatalf("grouped passenger did not use ordinary leave command: %+v %v", step, err)
	}
	var payload map[string]string
	if err := json.Unmarshal(step.Command.Payload, &payload); err != nil || payload["unit_id"] != "medium" || payload["army_id"] != "flight" {
		t.Fatal("left unrelated actor/group")
	}
	input.Projection.Units[0].ArmyID = ""
	input.Projection.Revision++
	step, err = NextOwnedTransportCommand(context.Background(), input, *plan)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandEmbark || step.Command.TargetID != "flex" {
		t.Fatal("admitted leave did not continue with reserved ordinary carrier")
	}
	input.Projection.Units[0].TransportID = "flex"
	input.Projection.Units[0].TileID = ""
	input.Projection.Revision++
	step, err = NextOwnedTransportCommand(context.Background(), input, *plan)
	if err != nil || step.Command == nil || step.Command.EntityID != "small" || step.Command.Type != engine.CommandArmyLeave {
		t.Fatal("partially loaded plan completed early/reassigned a reserved carrier")
	}
	input.Projection.Units[1].ArmyID = ""
	input.Projection.Units[1].TransportID = "small-deck"
	input.Projection.Units[1].TileID = ""
	input.Projection.Revision++
	step, err = NextOwnedTransportCommand(context.Background(), input, *plan)
	if err != nil || !step.Known || step.Status != retail.TaskComplete || step.Command != nil {
		t.Fatal("actual complete owned cargo membership was not required/recognized")
	}
}
func TestOwnedTransportSourceGreedyUnknownAndForeignGuards(t *testing.T) {
	input := ownedTransportFixture()
	input.Projection.Units[0], input.Projection.Units[1] = input.Projection.Units[1], input.Projection.Units[0]
	decision, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil || !decision.Known || decision.Reservation != nil {
		t.Fatal("optimal re-packing replaced source Small-first greedy rejection")
	}
	input = ownedTransportFixture()
	input.Projection.Rules.Units[1].Mobility = nil
	decision, err = ReserveOwnedTransport(context.Background(), input, "transport-1", "army:flight", "army:deck")
	if err != nil || decision.Known || decision.Reservation != nil {
		t.Fatal("unknown carrier capability became an actual reservation")
	}
	if _, err := ReserveOwnedTransport(context.Background(), input, "transport-1", "unit:foreign", "army:deck"); err == nil {
		t.Fatal("foreign requester reserved own transport")
	}
}
