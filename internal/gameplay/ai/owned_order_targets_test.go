package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"reflect"
	"testing"
)

func TestOwnedOrderObservedCityTargetsComeFromCurrentAuthorizedSnapshot(t *testing.T) {
	input := ownedOrderFixture()
	for i := range input.Projection.Tiles {
		input.Projection.Tiles[i].Terrain = "plains"
	}
	input.Projection.Cities = []visibility.CityProjection{{ID: "foreign", OwnerID: "enemy", TileID: "target"}}
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := tester.ObserveTarget(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || !facts.TargetValid.Known || !facts.TargetValid.Value || !facts.CurrentTargetValid.Known || facts.CurrentTargetValid.Value || facts.Identity != input.Identity() {
		t.Fatalf("actual observer city facts %+v/%v", facts, err)
	}
	result, err := tester.TestObserved(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK {
		t.Fatalf("observed current native city order %+v/%v", result, err)
	}
	input.Projection.Cities = nil
	tester, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = tester.TestObserved(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderNeedsTarget {
		t.Fatal("current visible city absence was not source NEEDS_TARGET")
	}
	input.Projection.Tiles[1].Stale = true
	input.Projection.Cities = []visibility.CityProjection{{ID: "memory", OwnerID: "enemy", TileID: "target", Stale: true}}
	tester, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = tester.TestObserved(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || result.Decision.Known {
		t.Fatal("stale last-seen city/absence became current target intelligence")
	}
}
func TestOwnedOrderObservedTargetsNeverGuessHiddenArmyAbsenceOrFirstVisibleUnitTraits(t *testing.T) {
	input := ownedOrderFixture()
	input.Projection.Rules.Orders[0].TargetPretest = []string{"EnemySpecialUnit"}
	input.Projection.Units = append(input.Projection.Units, visibility.UnitProjection{ID: "visible", OwnerID: "enemy", TileID: "target", TypeID: "B"})
	for i := range input.Projection.Tiles {
		input.Projection.Tiles[i].Terrain = "plains"
	}
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := tester.ObserveTarget(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || facts.TargetValid.Known {
		t.Fatal("partial visible roster guessed native first IsSpecialForces target trait")
	}
	before, err := tester.TestObserved(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil {
		t.Fatal(err)
	}
	input.Projection.Units[2].Health = -999
	input.Projection.Units[2].Movement = 999999
	input.Projection.Units[2].TypeID = "PRIVATE_HIDDEN_TYPE"
	other, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	after, err := other.TestObserved(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("foreign private/type trait changed missing native first-unit knowledge")
	}
	input.Projection.Rules.Orders[0].TargetPretest = []string{"EnemyArmy"}
	input.Projection.Units = input.Projection.Units[:2]
	other, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	facts, err = other.ObserveTarget(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || facts.TargetValid.Known {
		t.Fatal("no detected units became a hidden-army absence census")
	}
}
func TestOwnedOrderObservedSelfTargetUsesKnownOwnRosterWithoutHiddenWorldOrEntryDefaults(t *testing.T) {
	input := ownedOrderFixture()
	input.Projection.Rules.Orders[0].TargetPretest = []string{"OwnCity"}
	input.Projection.Cities = []visibility.CityProjection{{ID: "own", OwnerID: "own", TileID: "tile"}}
	input.Projection.Tiles = nil
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := tester.ObserveTarget(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "tile")
	if err != nil || !facts.TargetValid.Known || !facts.TargetValid.Value || !facts.CurrentTargetValid.Known || !facts.CurrentTargetValid.Value || facts.CanEnter.Known || facts.LoadTarget.Known {
		t.Fatalf("owner-only actual city roster or explicit missing entry/load facts lost %+v/%v", facts, err)
	}
}

func TestObservedOrderTradePresenceSkipsRouteOrigin(t *testing.T) {
	p := observedRouteFixture()
	p.Cities[0].TileID = "a"
	p.Cities[1].TileID = "b"
	p.Tiles = append(p.Tiles, visibility.TileProjection{ID: "a", Terrain: "land"}, visibility.TileProjection{ID: "b", Terrain: "land"})
	p.TradeRoutes[0].PathTileIDs = []string{"a", "pirate-tile", "b"}
	idx, err := prepareOwnedOrderTargets(context.Background(), p)
	if err != nil || idx.at("a").TradeRoute.Known || !idx.at("b").TradeRoute.Value {
		t.Fatal("route presence", idx, err)
	}
}
