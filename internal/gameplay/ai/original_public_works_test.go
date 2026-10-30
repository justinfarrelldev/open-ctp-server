package ai

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func publicWorksProgram(t *testing.T, base string) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["strategies.txt"] = []byte(base)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

const publicWorksStrategy = `BASE { PublicWorksReserve 1 MaxEvalTileImprovements 2 RoadUtilityBonus 100 ImproveProductionBonus 30 ImproveGrowthBonus 10 ImproveGoodBonus 5 ImproveSmallCityGrowthBonus 20 ImproveLargeCityProductionBonus 40 } OVERLAY { ImproveGrowthBonus 0 }`

func TestOriginalPublicWorksPolicyPinsPresenceDefaultsAndSourceBudget(t *testing.T) {
	ctx := context.Background()
	program := publicWorksProgram(t, publicWorksStrategy)
	active, err := program.Strategy("BASE", []string{"OVERLAY"})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := CompileOriginalPublicWorksPolicy(ctx, program, active)
	if err != nil || policy.CatalogHash() != program.ContentHash() || policy.TilePolicy().Growth != 0 || policy.TilePolicy().Production != 30 || policy.RoadBonus() != 100 || policy.Reserve() != 1 || policy.MaxEval() != 2 {
		t.Fatal("native public works coefficients/presence rebound", err)
	}
	plan, err := policy.Select(ctx, 11, []retail.PublicWorksGoal{{TileID: "first", ImprovementID: "road", Utility: 3, Cost: 4}, {TileID: "second", ImprovementID: "farm", Utility: 2, Cost: 6}, {TileID: "tail", ImprovementID: "mine", Utility: 1, Cost: 1}})
	if err != nil || len(plan.Goals) != 1 || plan.Spent != 4 {
		t.Fatal("binder did not apply strict original budget", err)
	}
	for _, kind := range []string{"missing", "negative-max", "negative-reserve"} {
		t.Run(kind, func(t *testing.T) {
			raw := publicWorksStrategy
			switch kind {
			case "missing":
				raw = strings.Replace(raw, "RoadUtilityBonus 100", "", 1)
			case "negative-max":
				raw = strings.Replace(raw, "MaxEvalTileImprovements 2", "MaxEvalTileImprovements -1", 1)
			case "negative-reserve":
				raw = strings.Replace(raw, "PublicWorksReserve 1", "PublicWorksReserve -1", 1)
			}
			p := publicWorksProgram(t, raw)
			s, _ := p.Strategy("BASE", nil)
			if _, err := CompileOriginalPublicWorksPolicy(ctx, p, s); err == nil {
				t.Fatal("missing/unsafe source getter admitted")
			}
		})
	}
	foreign := publicWorksProgram(t, strings.Replace(publicWorksStrategy, "RoadUtilityBonus 100", "RoadUtilityBonus 99", 1))
	other, _ := foreign.Strategy("BASE", nil)
	if _, err := CompileOriginalPublicWorksPolicy(ctx, program, other); err == nil {
		t.Fatal("foreign active strategy substituted")
	}
}
