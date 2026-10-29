package retail

import (
	"context"
	"errors"
	"testing"
)

func TestGoalDiplomacyCityTargetsDoNotInventCivilianClassificationAndCacheEstimatesRemainLabelled(t *testing.T) {
	facts := GoalDiplomacyFacts{Applies: goalBool(true), HasContact: goalBool(true), Effective: EffectiveRegardFacts{War: goalBool(true)}}
	policy := GoalDiplomacyPolicy{Targets: GoalTargetCity, Owners: GoalOwnerHotEnemy, GoodOrNeutral: true}
	got, err := AssessGoalDiplomacyCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatal("source civilian default=false for city targets replaced by missing army intelligence")
	}
	facts.Effective = effectiveRegardFacts(100)
	facts.Effective.Peace = goalBool(true)
	facts.Effective.DesireWar = DiplomaticDecision{Value: true, Known: true, Estimated: true}
	policy.Owners = GoalOwnerColdEnemy
	got, err = AssessGoalDiplomacyCompletion(context.Background(), policy, facts)
	if err != nil || got != (DiplomaticDecision{Known: true, Estimated: true}) {
		t.Fatal("actor estimated cached desire lost confidence in goal owner classification")
	}
	facts = GoalDiplomacyFacts{}
	policy = GoalDiplomacyPolicy{Owners: GoalOwnerNoContact}
	got, err = AssessGoalDiplomacyCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatal("contacted and no-contact branches both permit goal but uncertainty was invented")
	}
}
func TestGoalDiplomacyRejectsUnknownMasksAndCancellation(t *testing.T) {
	for _, policy := range []GoalDiplomacyPolicy{{Owners: ^GoalOwnerMask(0)}, {Targets: ^GoalTargetType(0)}} {
		if _, err := AssessGoalDiplomacyCompletion(context.Background(), policy, GoalDiplomacyFacts{}); err == nil {
			t.Fatal("unsupported goal owner/target mask admitted")
		}
	}
	if _, err := AssessGoalDiplomacyCompletion(nil, GoalDiplomacyPolicy{}, GoalDiplomacyFacts{}); err == nil {
		t.Fatal("nil context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AssessGoalDiplomacyCompletion(ctx, GoalDiplomacyPolicy{}, GoalDiplomacyFacts{}); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled owner classification ran")
	}
}
