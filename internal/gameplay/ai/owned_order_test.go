package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"strings"
	"testing"
)

func ownedOrderFixture() ControllerInput {
	p := ownCapabilityFixture()
	p.Rules.ContentHash = strings.Repeat("a", 64)
	p.Rules.Movement = &rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1}
	p.Rules.UnitActions = &visibility.UnitActionPolicyProjection{Version: rules.OriginalUnitActionStateVersion, SpecialActionMoveCost: 100}
	p.Rules.OrderSchemaVersion = rules.OriginalOrderSchemaVersion
	rangeValue := 1
	p.Rules.Orders = []rules.RuntimeOrderDefinition{{ID: "ORDER_SUE", SourceIndex: 0, Gold: 250, Move: 100, Range: &rangeValue, TargetPretest: []string{"EnemyCity"}, UnitPretest: []string{"CanSue"}}, {ID: "ORDER_MOVE", SourceIndex: 1, Move: 100, TargetPretest: []string{"MovePosition"}, UnitPretest: []string{"None"}}}
	p.Diplomacy = &visibility.DiplomacyProjection{Gold: 250}
	p.World = &visibility.WorldProjection{Width: 3, Height: 2, MinX: 10, MinY: -2, WrapX: true}
	p.Tiles = []visibility.TileProjection{{ID: "tile", X: 10, Y: -2}, {ID: "target", X: 12, Y: -2}}
	p.Rules.Units[0].OrderAbilities = &rules.RuntimeUnitOrderAbilities{Version: rules.OriginalUnitOrderAbilitiesVersion, Pretests: []string{"CanSue"}}
	p.Rules.Units[1].OrderAbilities = &rules.RuntimeUnitOrderAbilities{Version: rules.OriginalUnitOrderAbilitiesVersion, Pretests: []string{"CanSue"}}
	notFirst := false
	for i := range p.Units {
		p.Units[i].Movement = 300
		p.Units[i].FirstMove = &notFirst
		p.Units[i].ActionState = engine.NewUnitActionState(&rules.RuntimeRules{UnitActionStateVersion: rules.OriginalUnitActionStateVersion})
	}
	return ControllerInput{GameID: 41, Version: engine.AIControllerVersion, RulesHash: p.Rules.ContentHash, CatalogHash: strings.Repeat("b", 64), Projection: p}
}
func knownOrderTarget(input ControllerInput, orderID string, mode retail.ArmyOrderMode) OwnedOrderTargetFacts {
	return OwnedOrderTargetFacts{Identity: input.Identity(), Revision: input.Projection.Revision, Turn: input.Projection.Turn, AgentID: "army:stack", OrderID: orderID, TargetTileID: "target", Mode: mode, TargetValid: retail.GoalDecision{Value: true, Known: true}, CanEnter: retail.GoalDecision{Value: true, Known: true}, CargoCanEnter: retail.GoalDecision{Value: true, Known: true}}
}
func TestOwnedOrderTesterComposesActualReadinessNativeCapabilitiesGoldAndPinnedOrder(t *testing.T) {
	input := ownedOrderFixture()
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	target := knownOrderTarget(input, "ORDER_SUE", retail.OrderArmy)
	result, err := tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK || result.Identity != input.Identity() || result.Revision != input.Projection.Revision {
		t.Fatalf("bound native order result %+v/%v", result, err)
	}
	// At exact Gold=250 it passes. Actual 249 is LACKS_GOLD, despite physically
	// ready actors; target validity is still an explicit current observer fact.
	input.Projection.Diplomacy.Gold = 249
	poor, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = poor.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderLacksGold {
		t.Fatalf("actual ordinary own gold not consumed %+v/%v", result, err)
	}
	input.Projection.Diplomacy = nil
	missing, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = missing.Test(context.Background(), target)
	if err != nil || result.Decision.Known {
		t.Fatal("missing own treasury became zero/full")
	}
}
func TestOwnedOrderTesterCargoNeverBorrowsTopLevelCapabilityOrReadiness(t *testing.T) {
	input := ownedOrderFixture()
	p := &input.Projection
	p.Rules.Units[0].TransportCapacity = 3
	p.Units[1].ArmyID = ""
	p.Units[1].TransportID = "a"
	p.Units[1].TileID = ""
	*p.Units[0].ActionState.UsedSpecial = true
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	cargo := knownOrderTarget(input, "ORDER_SUE", retail.OrderCargo)
	result, err := tester.Test(context.Background(), cargo)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK {
		t.Fatalf("AI-036 spent carrier hid ready cargo %+v/%v", result, err)
	}
	*p.Units[0].ActionState.UsedSpecial = false
	*p.Units[1].ActionState.UsedSpecial = true
	tester, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = tester.Test(context.Background(), cargo)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderNoMovement {
		t.Fatalf("AI-036 ready carrier granted spent cargo readiness %+v/%v", result, err)
	}
	p.Rules.Units[1].OrderAbilities = &rules.RuntimeUnitOrderAbilities{Version: rules.OriginalUnitOrderAbilitiesVersion}
	tester, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = tester.Test(context.Background(), cargo)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderIllegal {
		t.Fatal("cargo borrowed carrier's public ability")
	}
}
func TestOwnedOrderTesterHasExactEmptyCargoAndUnknownLegacyNotDefaults(t *testing.T) {
	input := ownedOrderFixture()
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	target := knownOrderTarget(input, "ORDER_SUE", retail.OrderCargo)
	result, err := tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderIllegal {
		t.Fatal("empty complete cargo graph must be illegal without nullable dereference")
	}
	input.Projection.Rules.Units[0].OrderAbilities = nil
	input.Projection.Rules.Units[1].OrderAbilities = nil
	tester, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	target.Mode = retail.OrderArmy
	result, err = tester.Test(context.Background(), target)
	if err != nil || result.Decision.Known {
		t.Fatal("missing native unit abilities defaulted to all/none")
	}
}
func TestOwnedOrderTesterRejectsStaleForeignOrReboundTargetFrames(t *testing.T) {
	input := ownedOrderFixture()
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	base := knownOrderTarget(input, "ORDER_SUE", retail.OrderArmy)
	for _, change := range []func(*OwnedOrderTargetFacts){func(f *OwnedOrderTargetFacts) { f.Identity.GameID++ }, func(f *OwnedOrderTargetFacts) { f.Identity.PlayerID = "enemy" }, func(f *OwnedOrderTargetFacts) { f.Identity.RulesHash = strings.Repeat("c", 64) }, func(f *OwnedOrderTargetFacts) { f.Revision-- }, func(f *OwnedOrderTargetFacts) { f.Turn-- }, func(f *OwnedOrderTargetFacts) { f.AgentID = "army:foreign" }, func(f *OwnedOrderTargetFacts) { f.OrderID = "ORDER_FUTURE" }, func(f *OwnedOrderTargetFacts) { f.Mode = 99 }} {
		target := base
		change(&target)
		if _, err := tester.Test(context.Background(), target); err == nil {
			t.Fatal("foreign/stale/rebound order frame accepted")
		}
	}
}
