package retail

import (
	"context"
	"testing"
)

// CTPGoal::Get_Totally_Complete uses actor-relative owner contact/regard masks,
// not foreign opinions or hidden controller type. Active war satisfies HOT/COLD,
// not NEUTRAL; multiple mask bits are alternatives in native source order.
func TestGoalDiplomacyCompletionUsesSourceOwnerMasksAndContact(t *testing.T) {
	facts := GoalDiplomacyFacts{Applies: goalBool(true), HasContact: goalBool(true), Effective: EffectiveRegardFacts{War: goalBool(true)}}
	for _, test := range []struct {
		mask GoalOwnerMask
		want bool
	}{
		{GoalOwnerNeutral, true}, {GoalOwnerHotEnemy, false}, {GoalOwnerColdEnemy, false}, {GoalOwnerNeutral | GoalOwnerHotEnemy, false}, {GoalOwnerAlly, true},
	} {
		got, err := AssessGoalDiplomacyCompletion(context.Background(), GoalDiplomacyPolicy{Owners: test.mask}, facts)
		if err != nil || !got.Known || got.Value != test.want {
			t.Fatalf("wartime owner mask%d=%+v %v", test.mask, got, err)
		}
	}
	facts.HasContact = goalBool(false)
	got, err := AssessGoalDiplomacyCompletion(context.Background(), GoalDiplomacyPolicy{Owners: GoalOwnerHotEnemy}, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("uncontacted foreign target survived a no-contact-forbidden goal")
	}
	got, err = AssessGoalDiplomacyCompletion(context.Background(), GoalDiplomacyPolicy{Owners: GoalOwnerNoContact}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("explicit no-contact target was rejected")
	}
}
func TestGoalDiplomacyCivilianGuardAndUnknownFactsNeverReadForeignState(t *testing.T) {
	policy := GoalDiplomacyPolicy{Targets: GoalTargetAttackUnit, Owners: GoalOwnerHotEnemy, GoodOrNeutral: true}
	facts := GoalDiplomacyFacts{Applies: goalBool(true), HasContact: goalBool(true), Civilian: goalBool(true)}
	got, err := AssessGoalDiplomacyCompletion(context.Background(), policy, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("good/neutral civilian guard required irrelevant missing foreign intelligence")
	}
	facts.Civilian = nil
	facts.Effective = EffectiveRegardFacts{War: goalBool(true)}
	got, err = AssessGoalDiplomacyCompletion(context.Background(), policy, facts)
	if err != nil || got.Known {
		t.Fatal("unknown civilian classification became an actual military target")
	}
	facts.Applies = goalBool(false)
	got, err = AssessGoalDiplomacyCompletion(context.Background(), policy, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("barbarian/self/unowned exemption failed")
	}
	facts = GoalDiplomacyFacts{Applies: goalBool(true), HasContact: goalBool(true)}
	got, err = AssessGoalDiplomacyCompletion(context.Background(), GoalDiplomacyPolicy{Owners: GoalOwnerNoContact}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("source default diplomacy_match=true replaced by unknown for no regard-mask goal")
	}
}
