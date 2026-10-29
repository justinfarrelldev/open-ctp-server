package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestOriginalGarrisonPolicyBindsActiveDefensiveAndAllThreeOptionalCounts(t *testing.T) {
	program := goalStrengthProgram(t)
	strategy, err := program.Strategy("base", nil)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := ComposeOriginalGarrisonPolicy(strategy)
	if err != nil || policy.Offensive != 2 || policy.Defensive != 3 || policy.Ranged != 4 || policy.DefenseMatch != 0 {
		t.Fatal("active source counts/present Defensive constructor default changed")
	}
	needed, err := retail.ComputeNeededCityGarrison(context.Background(), &policy, 0, retail.GarrisonThreatObservation{Value: 100, Known: true})
	if err != nil || !needed.Known || needed.State.Count != 9 || needed.State.Strength != 0 {
		t.Fatal("compute-city minimum dropped ranged garrison or invented offensive defense ratio")
	}
	absent, err := program.Strategy("absent", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ComposeOriginalGarrisonPolicy(absent); err == nil {
		t.Fatal("missing optional getters/block became initialized zero source policy")
	}
	if _, err := ComposeOriginalGarrisonPolicy(nil); err == nil {
		t.Fatal("missing active strategy inferred")
	}
}
