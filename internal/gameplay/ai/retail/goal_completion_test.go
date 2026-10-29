package retail

import (
	"context"
	"testing"
)

func completionGold(value int64) *int64 { return &value }
func goalCompletionBaseline() GoalCompletionObservation {
	return GoalCompletionObservation{Invalid: GoalDecision{Known: true}, EntryAllowed: goalBool(true), TargetLegal: goalBool(true), Gold: completionGold(1000), Diplomacy: diplomaticKnown(false)}
}
func goalSpecialCompletionBaseline() GoalCompletionObservation {
	facts := goalCompletionBaseline()
	facts.ArmyInCity = goalBool(false)
	facts.ArmySpecial = goalBool(true)
	facts.ArmyVisible = goalBool(true)
	facts.ArmyHasAttack = goalBool(false)
	facts.OwnsTargetCell = goalBool(true)
	facts.ExpellableVisibleTarget = goalBool(true)
	facts.TargetArmySelf = goalBool(false)
	return facts
}

// CTPGoal::Get_Totally_Complete only completes on a justified applicable reason.
// Ordinary empty/unknown foreign intelligence is NOT actual target state. Every
// test has source-owned gold1000 and explicit current target/own policy facts.
func TestGoalTotalCompletionKnownReasonsAndMissingTargetIntelligence(t *testing.T) {
	facts := goalCompletionBaseline()
	got, err := AssessGoalCompletion(context.Background(), GoalCompletionPolicy{}, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatalf("baseline goal completed: %+v %v", got, err)
	}
	facts.TargetLegal = nil
	got, err = AssessGoalCompletion(context.Background(), GoalCompletionPolicy{}, facts)
	if err != nil || got.Known {
		t.Fatal("missing target legality became legal/illegal")
	}
	policy := GoalCompletionPolicy{GoldCost: 1001}
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("known insufficient own gold required irrelevant target legality")
	}
	facts = goalCompletionBaseline()
	policy.GoldCost = 1000
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatal("equality incorrectly completed affordable order")
	}
	facts = GoalCompletionObservation{Invalid: GoalDecision{Value: true, Known: true}}
	got, err = AssessGoalCompletion(context.Background(), GoalCompletionPolicy{}, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("known invalidity required unrelated unknown facts")
	}
}
func TestGoalTotalCompletionExcludesReversedOriginalFranchiseAndExpelGuards(t *testing.T) {
	facts := goalCompletionBaseline()
	facts.FranchiseOurs = goalBool(false)
	policy := GoalCompletionPolicy{Actions: GoalActionCreateFranchise}
	got, err := AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatal("AI-029: ordinary unfranchised target completed before first franchise")
	}
	facts.FranchiseOurs = goalBool(true)
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("known successful actor franchise did not complete")
	}
	facts = goalSpecialCompletionBaseline()
	policy = GoalCompletionPolicy{Targets: GoalTargetSpecialUnit, OrderTarget: GoalOrderEnemySpecialUnit, ArmyTargetReference: true}
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatalf("AI-030: positive visible expellable intruder incorrectly completed: %+v %v", got, err)
	}
	facts.ExpellableVisibleTarget = goalBool(false)
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("known no eligible expel target did not complete")
	}
}
func TestGoalChokePointCompletionRetainsSourceEarlyOwnershipReturn(t *testing.T) {
	facts := goalCompletionBaseline()
	facts.ChokeArmySelf = goalBool(false)
	facts.HasNukeAdvance = goalBool(false)
	policy := GoalCompletionPolicy{Targets: GoalTargetChokePoint, Actions: GoalActionPlantNuke}
	got, err := AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatalf("choke ownership early false was bypassed by later action gate: %+v %v", got, err)
	}
	facts.ChokeArmySelf = goalBool(true)
	facts.Satisfied = goalBool(false)
	facts.ArmiesAtGoal = goalBool(false)
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("own choke target failed to reach later source action checks")
	}
	facts.ChokeArmySelf = nil
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got.Known {
		t.Fatal("unknown choke ownership let a conditionally reached reason certify completion")
	}
	facts.Gold = completionGold(0)
	policy.GoldCost = 1
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("earlier source insolvency failed to complete before unknown choke branch")
	}
}
