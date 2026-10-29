package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestOwnedOrderAnyEligibleReadyPretestDoesNotCertifyAllArmyMembersReady(t *testing.T) {
	input := ownedOrderFixture()
	*input.Projection.Units[1].ActionState.UsedSpecial = true
	tester, err := NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	target := knownOrderTarget(input, "ORDER_SUE", retail.OrderArmy)
	result, err := tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK || !result.AllTopLevelReady.Known || result.AllTopLevelReady.Value {
		t.Fatalf("source any-valid pretest and all-member ExecuteOrder guard conflated %+v/%v", result, err)
	}
	input.Projection.Units[1].ActionState = nil
	tester, err = NewOwnedOrderTester(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result, err = tester.Test(context.Background(), target)
	if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK || result.AllTopLevelReady.Known {
		t.Fatal("unknown unrelated member readiness was fabricated while pretest had a ready actor")
	}
}
