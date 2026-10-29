package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"reflect"
	"sync"
	"testing"
)

func TestOriginalGoalOrderTestPolicyRejectsMalformedRangeAndTargets(t *testing.T) {
	negative := -1
	for _, order := range []rules.RuntimeOrderDefinition{{Range: &negative}, {TargetPretest: []string{"None", "None"}}, {TargetPretest: []string{"Future"}}} {
		if _, err := (OriginalGoalPolicy{Order: order}).OrderTestPolicy(); err == nil {
			t.Fatal("public goal/order binding produced unsupported policy")
		}
	}
}
func TestOwnedOrderTesterOwnsInputsAndQueriesAreReadOnlyConcurrent(t *testing.T) {
	input := ownedOrderFixture()
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	target := knownOrderTarget(input, "ORDER_SUE", retail.OrderArmy)
	want, err := tester.Test(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	input.Projection.Diplomacy.Gold = 0
	input.Projection.Rules.Orders[0].UnitPretest[0] = "Invalid"
	*input.Projection.Rules.Orders[0].Range = 0
	input.Projection.Rules.Units[0].OrderAbilities.Pretests[0] = "CanAttack"
	input.Projection.Rules.Units[1].OrderAbilities.Pretests[0] = "CanAttack"
	for _, u := range input.Projection.Units {
		*u.ActionState.UsedSpecial = true
	}
	input.Projection.World.Width = 1
	input.Projection.Tiles[0].X = 999
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := tester.Test(context.Background(), target)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("caller mutation/concurrent query changed pinned result %+v/%v", got, err)
			}
		}()
	}
	wg.Wait()
	pointer := want.BidResult()
	if pointer == nil {
		t.Fatal("known result missing native bid enum")
	}
	*pointer = retail.GoalOrderIllegal
	again, err := tester.Test(context.Background(), target)
	if err != nil || again.Decision.Value != retail.GoalOrderOK {
		t.Fatal("caller mutated prepared result through bid pointer")
	}
}
func TestOwnedOrderGeometryUsesActualSparseOriginWrapWithoutMissingPositionDefaults(t *testing.T) {
	input := ownedOrderFixture()
	input.Projection.Rules.Orders[1].TargetPretest = []string{"AdjacentPosition"}
	target := knownOrderTarget(input, "ORDER_MOVE", retail.OrderArmy)
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err := tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK {
		t.Fatal("source eight-neighbor geometry lost wrapped public coordinates")
	}
	input.Projection.World.WrapX = false
	tester, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderInvalidTarget {
		t.Fatal("nonadjacent public target accepted by native adjacency gate")
	}
	input.Projection.Tiles = input.Projection.Tiles[:1]
	tester, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = tester.Test(context.Background(), target)
	if err != nil || result.Decision.Known {
		t.Fatal("missing target coordinates became nonadjacent/adjacent")
	}
	target.TargetTileID = "tile"
	result, err = tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK {
		t.Fatal("actual same-tile comparison consumed missing target geometry")
	}
	target.CurrentTargetValid = retail.GoalDecision{Known: true}
	if _, err := tester.Test(context.Background(), target); err == nil {
		t.Fatal("contradictory same-position target facts admitted")
	}
}
func TestOwnedOrderTesterDoesNotReadForeignPrivateFactsOrMissingHistoryAsZero(t *testing.T) {
	input := ownedOrderFixture()
	input.Projection.Units = append(input.Projection.Units, visibility.UnitProjection{ID: "FOREIGN", OwnerID: "enemy", TypeID: "HIDDEN_TYPE", Movement: -99})
	target := knownOrderTarget(input, "ORDER_SUE", retail.OrderArmy)
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	before, err := tester.Test(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	input.Projection.Units[2].Movement = 999
	input.Projection.Units[2].Health = 123456
	other, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	after, err := other.Test(context.Background(), target)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("foreign private facts changed current own order result")
	}
	for i := 0; i < 2; i++ {
		input.Projection.Units[i].ActionState = nil
	}
	unknown, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	after, err = unknown.Test(context.Background(), target)
	if err != nil || after.Decision.Known || after.BidResult() != nil {
		t.Fatal("unrecorded action history became ready/spent native enum")
	}
}
func TestOwnedNativeOrderResultFeedsSourceBidWithoutBecomingCommandPermission(t *testing.T) {
	input := ownedOrderFixture()
	for _, u := range input.Projection.Units {
		*u.ActionState.UsedSpecial = true
	}
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err := tester.Test(context.Background(), knownOrderTarget(input, "ORDER_SUE", retail.OrderArmy))
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderNoMovement {
		t.Fatal("expected actual native NO_MOVEMENT")
	}
	resources, err := ObserveOwnedResources(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	facts := resources.Capabilities[0].BidFacts(0, 0)
	no, yes := false, true
	facts.FuelLimited = &no
	facts.UnitOrderTest = result.BidResult()
	facts.CanEnterTarget = &yes
	bid, err := retail.AssessGoalBidPretest(context.Background(), retail.GoalBidPretestPolicy{}, facts)
	if err != nil || !bid.Known || !bid.Value {
		t.Fatalf("native allocation must accept a NO_MOVEMENT capability bid %+v/%v", bid, err)
	}
	// The allocated unit has not moved, spent gold, gained readiness or been
	// granted any command by constructing/querying these native policy facts.
	for _, u := range input.Projection.Units {
		if u.Movement != 300 || !*u.ActionState.UsedSpecial {
			t.Fatal("order/bid observation changed actual resources")
		}
	}
}
