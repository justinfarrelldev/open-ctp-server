package ai

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func TestBarbarianPlannerUsesPublicFactionRoleAndNeverResearches(t *testing.T) {
	projection := visibility.Projection{Players: []visibility.PlayerIdentity{{ID: "barb", IsBarbarian: true}}, Research: &visibility.ResearchProjection{Available: []string{"advance"}}}
	candidates, err := planProjection(projection, "barb", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range candidates {
		if !engine.BarbarianCommandAllowed(c.Type) {
			t.Fatalf("barbarian planner selected %s", c.Type)
		}
	}
	if len(candidates) == 0 {
		t.Fatal("barbarian cannot close its turn")
	}
}
