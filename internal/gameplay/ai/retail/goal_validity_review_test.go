package retail

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestGoalInvalidityVisibleArmyMemberProvesNonemptyWithoutForeignCensus(t *testing.T) {
	facts := GoalTargetObservation{Types: GoalTargetAttackUnit, ArmyExists: goalBool(true), ArmyNonempty: goalBool(true)}
	got, err := AssessGoalInvalidity(context.Background(), facts)
	if err != nil || got != (GoalDecision{Known: true}) {
		t.Fatalf("visible member could not certify nonempty without exact foreign count: %+v %v", got, err)
	}
	facts.ArmyCount = goalArmyCount(0)
	if _, err := AssessGoalInvalidity(context.Background(), facts); err == nil {
		t.Fatal("contradictory exact zero and known nonempty army admitted")
	}
}

func TestGoalInvalidityOrderedCellReturnsAndIndependentUnknownCityReasons(t *testing.T) {
	for _, test := range []struct {
		name  string
		facts GoalTargetObservation
		want  GoalDecision
	}{
		{"endgame-stops-hut", GoalTargetObservation{Types: GoalTargetEndgame | GoalTargetGoodyHut, EndgamePresent: goalBool(true), GoodyPresent: goalBool(false)}, GoalDecision{Known: true}},
		{"unknown-endgame-stops-explored", GoalTargetObservation{Types: GoalTargetEndgame | GoalTargetUnexplored, Explored: goalBool(true)}, GoalDecision{}},
		{"earlier-city-unknown-not-erased", GoalTargetObservation{Types: GoalTargetCity | GoalTargetEndgame, EndgamePresent: goalBool(true)}, GoalDecision{}},
		{"known-later-removal-despite-unknown-city", GoalTargetObservation{Types: GoalTargetCity | GoalTargetEndgame, EndgamePresent: goalBool(false)}, GoalDecision{Value: true, Known: true}},
		{"foreign-goal-now-owned", GoalTargetObservation{Types: GoalTargetImprovement, CityExists: goalBool(true), CityOwnerSelf: goalBool(true)}, GoalDecision{Value: true, Known: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := AssessGoalInvalidity(context.Background(), test.facts)
			if err != nil || got != test.want {
				t.Fatalf("ordered invalidity=%+v %v want %+v", got, err, test.want)
			}
		})
	}
}
func TestGoalInvalidityRejectsMalformedCountsFlagsAndCancellation(t *testing.T) {
	for _, facts := range []GoalTargetObservation{
		{Types: ^GoalTargetType(0)},
		{Types: GoalTargetAttackUnit, ArmyCount: goalArmyCount(-1)},
		{Types: GoalTargetAttackUnit, ArmyCount: goalArmyCount(math.MaxInt32 + 1)},
		{Types: GoalTargetAttackUnit, ArmyExists: goalBool(false), ArmyCount: goalArmyCount(1)},
	} {
		if _, err := AssessGoalInvalidity(context.Background(), facts); err == nil {
			t.Fatal("malformed goal target admitted")
		}
	}
	if _, err := AssessGoalInvalidity(nil, GoalTargetObservation{}); err == nil {
		t.Fatal("nil context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AssessGoalInvalidity(ctx, GoalTargetObservation{}); !errors.Is(err, context.Canceled) {
		t.Fatal("pre-canceled target assessment ran")
	}
	if _, err := AssessGoalRemoval(GoalDecision{Value: true}, GoalDecision{}, false); err == nil {
		t.Fatal("unknown true invalidity admitted")
	}
}
