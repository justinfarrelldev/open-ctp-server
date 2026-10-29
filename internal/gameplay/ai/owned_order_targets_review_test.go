package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"reflect"
	"testing"
)

func TestPreparedObservedOrderTargetsOwnTheirCurrentObjectAndTerritoryFacts(t *testing.T) {
	input := ownedOrderFixture()
	owner := "own"
	input.Projection.Tiles[1].Terrain = "plains"
	input.Projection.Tiles[1].OwnerID = &owner
	input.Projection.Cities = []visibility.CityProjection{{ID: "foreign", OwnerID: "enemy", TileID: "target"}}
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	before, err := tester.ObserveTarget(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || !before.SpecialOwnTile.Known || !before.SpecialOwnTile.Value || !before.AttackEligible.Known || !before.AttackEligible.Value {
		t.Fatal("actual current territory/foreign city attack fact missing", err)
	}
	owner = "enemy"
	input.Projection.Tiles[1].Stale = true
	input.Projection.Cities[0].OwnerID = "own"
	input.Projection.Cities[0].Stale = true
	after, err := tester.ObserveTarget(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("caller changed prepared current target facts")
	}
}
func TestObservedOrderQueriesRejectMissingForeignOrCancelledScopeWithoutInventedFacts(t *testing.T) {
	input := ownedOrderFixture()
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []struct {
		agent, order, target string
		mode                 retail.ArmyOrderMode
	}{{"army:foreign", "ORDER_SUE", "target", retail.OrderArmy}, {"army:stack", "ORDER_FUTURE", "target", retail.OrderArmy}, {"army:stack", "ORDER_SUE", "", retail.OrderArmy}, {"army:stack", "ORDER_SUE", "target", 99}} {
		if _, err := tester.ObserveTarget(context.Background(), query.agent, query.order, query.mode, query.target); err == nil {
			t.Fatal("invalid target observation query admitted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := tester.TestObserved(ctx, "army:stack", "ORDER_MOVE", retail.OrderArmy, "target"); err == nil {
		t.Fatal("cancelled constant-target order returned a result")
	}
	if _, err := tester.ObserveTarget(nil, "army:stack", "ORDER_MOVE", retail.OrderArmy, "target"); err == nil {
		t.Fatal("nil target context admitted")
	}
}
func TestObservedOrderCityPresenceDoesNotTurnMissingOwnerIntoForeignAttackEligibility(t *testing.T) {
	input := ownedOrderFixture()
	input.Projection.Cities = []visibility.CityProjection{{ID: "visible-owner-unknown", TileID: "target"}}
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal("current object presence must not require unavailable owner intelligence", err)
	}
	facts, err := tester.ObserveTarget(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || !facts.TargetValid.Known || !facts.TargetValid.Value || facts.AttackEligible.Known {
		t.Fatal("missing owner became foreign attack ownership or erased actual city presence")
	}
}
func TestObservedOrderTargetsDoNotTreatIncompleteLegacyCellsAsEmpty(t *testing.T) {
	input := ownedOrderFixture()
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := tester.ObserveTarget(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || facts.TargetValid.Known {
		t.Fatal("legacy geometry-only tile certified absence of current city")
	}
	facts, err = tester.ObserveTarget(context.Background(), "army:stack", "ORDER_MOVE", retail.OrderArmy, "target")
	if err != nil || !facts.TargetValid.Known || !facts.TargetValid.Value || facts.CanEnter.Known || facts.LoadCurrent.Known {
		t.Fatal("native independent MovePosition target incorrectly consumed unavailable entry/load/cell data")
	}
}
