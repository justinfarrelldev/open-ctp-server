package retail

import (
	"context"
	"testing"
)

// Original goal.cdb also admits Border/Random (selected GOAL_PATROL and
// GOAL_WANDER). They do not add Get_Invalid/Get_Totally_Complete branches. Self
// is admitted owner metadata, not an effective foreign-regard category.
func TestOriginalGoalBorderRandomAndSelfMasksRetainNativeGenericBranches(t *testing.T) {
	types := GoalTargetBorder | GoalTargetRandom
	invalid, err := AssessGoalInvalidity(context.Background(), GoalTargetObservation{Types: types})
	if err != nil || invalid != (GoalDecision{Known: true}) {
		t.Fatalf("schema target flags rejected/changed generic invalidity: %+v %v", invalid, err)
	}
	complete, err := AssessGoalCompletion(context.Background(), GoalCompletionPolicy{Targets: types}, goalCompletionBaseline())
	if err != nil || complete != diplomaticKnown(false) {
		t.Fatalf("schema target flags rejected/changed generic completion: %+v %v", complete, err)
	}
	diplomatic, err := AssessGoalDiplomacyCompletion(context.Background(), GoalDiplomacyPolicy{Targets: types, Owners: GoalOwnerSelf}, GoalDiplomacyFacts{Applies: goalBool(false)})
	if err != nil || diplomatic != diplomaticKnown(false) {
		t.Fatalf("self metadata became foreign diplomacy: %+v %v", diplomatic, err)
	}
}
