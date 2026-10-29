package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// CTPGoal::Pretest_Bid uses independent City/Self OR hut land predicates,
// unlike Compute_Needed_Troop_Flow's ordered target-family returns. The exact
// native CanBombard class bit matters, not an inferred unit role/domain.
func TestOriginalGoalBidPretestPolicyUsesSourceClassAndIndependentTargetFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		goal OriginalGoalPolicy
		want retail.GoalBidPretestPolicy
	}{
		{"bombard class", OriginalGoalPolicy{RequiredClass: retail.ClassBombard | retail.ClassAttack}, retail.GoalBidPretestPolicy{RequireBombardTarget: true}},
		{"own city plus route", OriginalGoalPolicy{Targets: retail.GoalTargetCity | retail.GoalTargetTradeRoute, Owners: retail.GoalOwnerSelf}, retail.GoalBidPretestPolicy{RequireLand: true}},
		{"foreign city", OriginalGoalPolicy{Targets: retail.GoalTargetCity, Owners: retail.GoalOwnerHotEnemy}, retail.GoalBidPretestPolicy{}},
		{"hut", OriginalGoalPolicy{Targets: retail.GoalTargetGoodyHut}, retail.GoalBidPretestPolicy{RequireLand: true}},
		{"settle is order-tested", OriginalGoalPolicy{Targets: retail.GoalTargetSettleLand}, retail.GoalBidPretestPolicy{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.goal.BidPretestPolicy(); got != tc.want {
				t.Fatalf("goal source bid policy=%+v want%+v", got, tc.want)
			}
		})
	}
	program, public := originalGoalBindingFixture(t)
	policies, err := CompileOriginalGoalPolicies(context.Background(), program, public)
	if err != nil {
		t.Fatal(err)
	}
	patrol, _ := policies.Goal("GOAL_PATROL")
	if patrol.BidPretestPolicy() != (retail.GoalBidPretestPolicy{}) {
		t.Fatal("NoTransport/border/improvement source flags became unrelated capability gates")
	}
}
