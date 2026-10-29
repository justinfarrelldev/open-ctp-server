package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func TestActualOwnedNativeBidKnowledgeSurvivesMissingFirstTargetReadinessAndGold(t *testing.T) {
	input := ownedOrderFixture()
	input.Projection.Rules.Orders[0].TargetPretest = []string{"EnemySpecialUnit"}
	input.Projection.Diplomacy = nil
	for i := range input.Projection.Units {
		input.Projection.Units[i].ActionState = nil
	}
	input.Projection.Units = append(input.Projection.Units, visibility.UnitProjection{ID: "detected", OwnerID: "enemy", TileID: "target", TypeID: "B"})
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err := tester.TestObserved(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
	if err != nil || result.Decision.Known || result.BidResult() != nil || result.BidPredicate() == nil || !*result.BidPredicate() {
		t.Fatalf("native exact enum unavailable but non-ILLEGAL bid reason known %+v/%v", result, err)
	}
	resources, err := ObserveOwnedResources(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	facts := result.WithBidFacts(resources.Capabilities[0].BidFacts(0, 0))
	no, yes := false, true
	facts.FuelLimited = &no
	facts.CanEnterTarget = &yes
	bid, err := retail.AssessGoalBidPretest(context.Background(), retail.GoalBidPretestPolicy{}, facts)
	if err != nil || !bid.Known || !bid.Value {
		t.Fatalf("native sufficient normal bid proof lost in actual producer -> pretest %+v/%v", bid, err)
	}
	proof := result.BidPredicate()
	*proof = false
	if !*result.BidPredicate() {
		t.Fatal("caller changed owned result proof through returned pointer")
	}
	if facts.UnitOrderTest != nil || facts.CargoOrderBidPass != nil {
		t.Fatal("sufficient proof fabricated enum or wrong-mode result")
	}
}
func TestActualCargoUnknownInvalidTargetDoesNotBorrowNormalBidProof(t *testing.T) {
	input := ownedOrderFixture()
	input.Projection.Rules.Units[0].TransportCapacity = 3
	input.Projection.Units[1].ArmyID = ""
	input.Projection.Units[1].TransportID = "a"
	input.Projection.Units[1].TileID = ""
	input.Projection.Rules.Orders[0].TargetPretest = []string{"EnemySpecialUnit"}
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err := tester.TestObserved(context.Background(), "army:stack", "ORDER_SUE", retail.OrderCargo, "target")
	if err != nil || result.Decision.Known || result.BidPredicate() != nil {
		t.Fatal("cargo possible invalid-target incorrectly became a bid pass")
	}
	facts := result.WithBidFacts(retail.GoalBidPretestFacts{})
	if facts.UnitOrderBidPass != nil || facts.CargoOrderBidPass != nil {
		t.Fatal("unknown cargo facts silently became normal/known result")
	}
}
