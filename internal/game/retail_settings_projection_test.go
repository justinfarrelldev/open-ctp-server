package game

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func TestRetailSelectedSettingsAreExplicitInClientProjection(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	pin, err := serverRuntimePinForSetupRules(`["difficulty:impossible","barbarian-risk:raging-hordes","bloodlust:on","pollution:off"]`)
	if err != nil {
		t.Fatal(err)
	}
	state, err := initialGameplayState(startingAdvanceSnapshot(), "sequential", pin, []GamePlayer{{AccountID: 7}, {AccountID: 8}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := visibility.Project(state, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	if p.Rules == nil || p.Rules.Setup == nil {
		t.Fatal("client has no applied settings contract")
	}
	s := p.Rules.Setup
	if s.DifficultyID != "impossible" || s.DifficultyEffects == nil || s.DifficultyEffects.BaseScore != 4600 || s.BarbarianRisk != "raging-hordes" || !s.Bloodlust || s.Pollution {
		t.Fatalf("projection does not describe applied settings: %+v", s)
	}
}
