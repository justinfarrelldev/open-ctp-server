package retail

import (
	"context"
	"testing"
)

func goalBool(value bool) *bool        { return &value }
func goalArmyCount(value int64) *int64 { return &value }

// CTPGoal::Get_Invalid has ordered target-family branches. In particular a
// valid nonempty army returns false BEFORE later cell-target flags are tested.
// Fixtures use only explicit actor observations; no world/RNG is available.
func TestGoalInvalidityPreservesSourceArmyPrecedenceAndUnknownIntelligence(t *testing.T) {
	facts := GoalTargetObservation{Types: GoalTargetAttackUnit | GoalTargetGoodyHut, ArmyExists: goalBool(true), ArmyCount: goalArmyCount(1), GoodyPresent: goalBool(false)}
	result, err := AssessGoalInvalidity(context.Background(), facts)
	if err != nil || !result.Known || result.Value {
		t.Fatalf("valid army fell through to unrelated hut: %+v %v", result, err)
	}
	facts.ArmyCount = goalArmyCount(0)
	result, err = AssessGoalInvalidity(context.Background(), facts)
	if err != nil || !result.Known || !result.Value {
		t.Fatal("known empty army target survived")
	}
	facts.ArmyExists = nil
	facts.ArmyCount = nil
	result, err = AssessGoalInvalidity(context.Background(), facts)
	if err != nil || result.Known {
		t.Fatal("unobserved army converted to actual invalid/valid")
	}
}
func TestGoalInvalidityUsesOwnedPublicCityAndMonotonicExplorationFacts(t *testing.T) {
	for _, test := range []struct {
		name  string
		facts GoalTargetObservation
		want  GoalDecision
	}{
		{"lost-own-city", GoalTargetObservation{Types: GoalTargetCity, CityExists: goalBool(true), TargetOwnerSelf: true, CityOwnerSelf: goalBool(false)}, GoalDecision{Value: true, Known: true}},
		{"foreign-city", GoalTargetObservation{Types: GoalTargetCity, CityExists: goalBool(true), CityOwnerSelf: goalBool(false)}, GoalDecision{Known: true}},
		{"unknown-city-owner", GoalTargetObservation{Types: GoalTargetTradeRoute, CityExists: goalBool(true)}, GoalDecision{}},
		{"explored", GoalTargetObservation{Types: GoalTargetUnexplored, Explored: goalBool(true)}, GoalDecision{Value: true, Known: true}},
		{"endgame-removed", GoalTargetObservation{Types: GoalTargetEndgame, EndgamePresent: goalBool(false)}, GoalDecision{Value: true, Known: true}},
		{"unknown-hut", GoalTargetObservation{Types: GoalTargetGoodyHut}, GoalDecision{}},
		{"generic-location", GoalTargetObservation{}, GoalDecision{Known: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := AssessGoalInvalidity(context.Background(), test.facts)
			if err != nil || got != test.want {
				t.Fatalf("invalidity=%+v %v want %+v", got, err, test.want)
			}
		})
	}
}
func TestGoalInvaliditySettlementNeverTreatsMissingLegalityAsSuccess(t *testing.T) {
	for _, test := range []struct {
		can, city *bool
		want      GoalDecision
	}{
		{nil, nil, GoalDecision{}}, {goalBool(true), nil, GoalDecision{}}, {nil, goalBool(true), GoalDecision{Value: true, Known: true}}, {goalBool(false), nil, GoalDecision{Value: true, Known: true}}, {goalBool(true), goalBool(false), GoalDecision{Known: true}},
	} {
		got, err := AssessGoalInvalidity(context.Background(), GoalTargetObservation{Types: GoalTargetSettleLand, CanSettle: test.can, CityOnCell: test.city})
		if err != nil || got != test.want {
			t.Fatalf("settlement invalidity=%+v %v want %+v", got, err, test.want)
		}
	}
}
func TestGoalRemovalCombinesKnownReasonsWithoutInventingKnowledge(t *testing.T) {
	for _, test := range []struct {
		invalid, complete GoalDecision
		remove            bool
		want              GoalDecision
	}{
		{GoalDecision{Value: true, Known: true}, GoalDecision{}, false, GoalDecision{Value: true, Known: true}},
		{GoalDecision{}, GoalDecision{Value: true, Known: true}, true, GoalDecision{Value: true, Known: true}},
		{GoalDecision{}, GoalDecision{Known: true}, true, GoalDecision{}},
		{GoalDecision{Known: true}, GoalDecision{}, false, GoalDecision{Known: true}},
	} {
		got, err := AssessGoalRemoval(test.invalid, test.complete, test.remove)
		if err != nil || got != test.want {
			t.Fatalf("goal removal=%+v %v want %+v", got, err, test.want)
		}
	}
}
