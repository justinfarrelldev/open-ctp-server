package ai

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func ownedRefuelFixture() ControllerInput {
	p := ownedRouteFixture()
	p.Units = p.Units[:1]
	p.Units[0].ArmyID = ""
	p.Units[0].Movement = 100
	p.Units[0].MaxMovement = 100
	p.Units[0].Fuel.Remaining = 400
	p.Rules.Units[0].Effects = []rules.RuntimeStarterEffect{{Kind: engine.EffectNoFuelThenCrash}}
	p.Rules.ContentHash = strings.Repeat("a", 64)
	p.Installations = []visibility.InstallationProjection{{ID: "airport", TileID: "t3", PositionKnown: true, X: 3, Airport: true}}
	return ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: p.Rules.ContentHash, CatalogHash: strings.Repeat("b", 64), Projection: p}
}

// ExecuteOpportunityActions/RefuelAirplane: idle fuel-limited own aircraft uses
// owned facilities, normal movement prefixes, then actual carrier membership.
func TestOwnedRefuelMissionUsesRealMovementAndWaitsForActualFacilityArrival(t *testing.T) {
	input := ownedRefuelFixture()
	begin, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil || !begin.Known || begin.Mission == nil {
		t.Fatalf("source refuel begin=%+v %v", begin, err)
	}
	mission := *begin.Mission
	step, err := NextOwnedRefuelCommand(context.Background(), input, mission)
	if err != nil || !step.Known || step.Status != retail.TaskInProgress || step.Command == nil || step.Command.Type != engine.CommandMoveUnit {
		t.Fatalf("source refuel movement=%+v %v", step, err)
	}
	input.Projection.Units[0].TileID = "t1"
	input.Projection.Units[0].Movement = 0
	input.Projection.Units[0].Fuel.Remaining = 300
	input.Projection.Revision++
	step, err = NextOwnedRefuelCommand(context.Background(), input, mission)
	if err != nil || !step.Known || step.Status != retail.TaskAlreadyMoved || step.Command != nil {
		t.Fatal("refuel mission repeated exhausted movement or completed before arrival")
	}
	input.Projection.Units[0].TileID = "t3"
	input.Projection.Revision++
	step, err = NextOwnedRefuelCommand(context.Background(), input, mission)
	if err != nil || !step.Known || step.Status != retail.TaskComplete || step.Command != nil {
		t.Fatal("actual owned airport arrival did not finish mission without bookkeeping move")
	}
}
func TestOwnedRefuelMissionNativeCompletedSleepOrderDoesNotSuppressFuelOpportunity(t *testing.T) {
	input := ownedRefuelFixture()
	input.Projection.Units[0].Asleep = true
	begin, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil || !begin.Known || begin.Mission == nil {
		t.Fatal("completed native Sleep order flag was mistaken for an existing order and suppressed fuel opportunity")
	}
}
func TestOwnedRefuelMissionForeignCityDoesNotAssumeUnauthorizedFuelPermission(t *testing.T) {
	input := ownedRefuelFixture()
	input.Projection.Cities = []visibility.CityProjection{{ID: "foreign-city", OwnerID: "enemy", TileID: "t0"}}
	begin, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil || !begin.Known || begin.Mission == nil || begin.Mission.TargetID != "airport" {
		t.Fatal("source unconditional any-city refuel assumption bypassed actual owned facility permission")
	}
}
func TestOwnedRefuelMissionDoesNotStealOrdersOrInventFuelAndCarrierSuccess(t *testing.T) {
	input := ownedRefuelFixture()
	input.Projection.MovementOrders = []engine.MovementOrder{{UnitID: "a", PlayerID: "own", UnitIDs: []string{"a"}, TileID: "t0", CommandID: "prior"}}
	begin, err := BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil || !begin.Known || begin.Mission != nil {
		t.Fatal("opportunity refuel stole existing ordinary orders")
	}
	input = ownedRefuelFixture()
	input.Projection.Units[0].Fuel = nil
	begin, err = BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "unit:a")
	if err != nil || begin.Known || begin.Mission != nil {
		t.Fatal("missing legacy current fuel became eligible/full refuel mission")
	}
	input = ownedTransportFixture()
	input.Projection.Rules.Movement = &rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1}
	begin, err = BeginOwnedRefuelMission(context.Background(), input, "refuel-1", "army:flight")
	if err != nil || !begin.Known || begin.Mission == nil || begin.Mission.Transport == nil {
		t.Fatalf("owned compatible current carrier mission=%+v %v", begin, err)
	}
	step, err := NextOwnedRefuelCommand(context.Background(), input, *begin.Mission)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandArmyLeave || step.Status == retail.TaskComplete {
		t.Fatal("source carrier refuel did not use actual ordinary loading task")
	}
	for index, carrier := range []string{"flex", "small-deck"} {
		input.Projection.Units[index].ArmyID = ""
		input.Projection.Units[index].TileID = ""
		input.Projection.Units[index].TransportID = carrier
	}
	input.Projection.Revision++
	step, err = NextOwnedRefuelCommand(context.Background(), input, *begin.Mission)
	if err != nil || !step.Known || step.Status != retail.TaskComplete {
		t.Fatal("actual reserved loaded aircraft did not finish carrier refuel mission")
	}
}
