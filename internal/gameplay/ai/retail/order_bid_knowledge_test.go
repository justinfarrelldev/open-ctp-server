package retail

import (
	"context"
	"testing"
)

func TestNativeOrderBidPredicateCanBeKnownWithoutInventingExactOrderEnum(t *testing.T) {
	// CTPGoal::Pretest_Bid only rejects ILLEGAL on the normal branch. A known
	// eligible actor cannot yield ILLEGAL even if target/gold/readiness are unknown.
	f := nativeOrderFacts()
	f.TargetValid = GoalDecision{}
	f.CanAfford = GoalDecision{}
	f.Actors[0].Ready = GoalDecision{}
	normal, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: 1}, OrderArmy, f)
	if err != nil || normal.Known || !normal.BidPass.Known || !normal.BidPass.Value {
		t.Fatalf("missing native enum lost independently certain normal bid predicate %+v/%v", normal, err)
	}
	cargo, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: 1}, OrderCargo, f)
	if err != nil || cargo.Known || cargo.BidPass.Known {
		t.Fatal("cargo possible INVALID_TARGET was mistaken for a known bid pass")
	}
	f.SamePosition = orderFact(true)
	cargo, err = AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: 1}, OrderCargo, f)
	if err != nil || !cargo.BidPass.Known || !cargo.BidPass.Value || cargo.Value != GoalOrderNeedsTarget {
		t.Fatal("source cargo target-prompt bid pass lost")
	}
	f.Actors[0].Valid = GoalDecision{}
	normal, err = AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: 1}, OrderArmy, f)
	if err != nil || normal.BidPass.Known {
		t.Fatal("unknown actor capability fabricated non-ILLEGAL certainty")
	}
	f.Actors = nil
	normal, err = AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{}, OrderArmy, f)
	if err != nil || !normal.BidPass.Known || normal.BidPass.Value {
		t.Fatal("actual empty actor list became a possible bid pass")
	}
}
func TestCargoOrderUnknownEnumStillProvesEveryPossibleOutcomeRejected(t *testing.T) {
	f := nativeOrderFacts()
	f.TargetValid = orderFact(false)
	f.Actors[0].Valid = GoalDecision{}
	result, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: 1}, OrderCargo, f)
	if err != nil || result.Known || !result.BidPass.Known || result.BidPass.Value {
		t.Fatalf("unknown ILLEGAL vs INVALID_TARGET should still prove cargo bid false %+v/%v", result, err)
	}
}
func TestGoalBidPretestConsumesIndependentNativeOrderPredicateWithoutDefaultEnum(t *testing.T) {
	no, yes := false, true
	zero := int64(0)
	facts := GoalBidPretestFacts{FuelLimited: &no, Transports: &zero, HasCargo: &no, CanNukeCity: &no, CanEnterTarget: &yes, UnitOrderBidPass: &yes}
	result, err := AssessGoalBidPretest(context.Background(), GoalBidPretestPolicy{}, facts)
	if err != nil || !result.Known || !result.Value {
		t.Fatalf("native sufficient non-ILLEGAL predicate lost without enum %+v/%v", result, err)
	}
	illegal := GoalOrderIllegal
	facts.UnitOrderTest = &illegal
	if _, err := AssessGoalBidPretest(context.Background(), GoalBidPretestPolicy{}, facts); err == nil {
		t.Fatal("contradictory native enum/predicate admitted")
	}
	facts.UnitOrderTest = nil
	facts.UnitOrderBidPass = nil
	result, err = AssessGoalBidPretest(context.Background(), GoalBidPretestPolicy{}, facts)
	if err != nil || result.Known {
		t.Fatal("missing enum AND predicate silently defaulted to allowed/illegal")
	}
}
