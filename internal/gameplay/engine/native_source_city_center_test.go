package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestNativeSourceCityCenterDistance(t *testing.T) {
	grid, err := topology.New(topology.Donut, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	state := State{Topology: &grid}
	for _, tc := range []struct {
		x, y int
		want float64
	}{{0, 0, 0}, {7, 0, 1}, {2, 1, 5}, {0, 7, 1}} {
		d, err := nativeSourceCityCenterDistance(state, NativeSourceGoal{X: tc.x, Y: tc.y}, nativeSourceCityCenter{})
		if err != nil || d != tc.want {
			t.Fatalf("(%d,%d) = %v, %v; want %v", tc.x, tc.y, d, err, tc.want)
		}
	}
	if _, err := nativeSourceCityCenterDistance(state, NativeSourceGoal{}, nativeSourceCityCenter{X: 8}); err == nil {
		t.Fatal("accepted out-of-world center")
	}
}

// The selected catalog's GOAL_DEFEND currently gives distance zero weight;
// a city need not be the empire center for its actual priority to be defined.
func TestNativeSourceCityPriorityAwayFromRetainedCenter(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("set CTP_ORIGINAL_AI_INSTALLATION for selected city policy")
	}
	base := filepath.Join(root, "ctp2_data", "default")
	refs, err := rules.LoadOriginalAIReferences(filepath.Join(base, "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := rules.LoadOriginalAI(filepath.Join(base, "aidata"), refs)
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	db, err := rules.LoadRetailRulesWithOriginalOrders(filepath.Join(base, "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	r := rules.ProjectRetailRuntime(db)
	_, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(context.Background(), program, goalpolicy.OrderPin{ContentHash: hash, OrderSchemaVersion: r.OrderSchemaVersion, OrderSourceSHA256: r.OrderSourceSHA256, Orders: r.Orders})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := policies.Goal("GOAL_DEFEND")
	if !ok {
		t.Fatal("missing selected goal")
	}
	strategy, err := program.NewRetainedStrategy("STRATEGY_DEFAULT")
	if err != nil {
		t.Fatal(err)
	}
	in := NativeSourceCityEvaluation{Center: &nativeSourceCityCenter{X: 1, Y: 1}, Strategy: strategy, Estimated: true, Facts: NativeSourcePriorityFacts{CanUseSea: true, HomeSquaredDistance: 4, EnemySquaredDistance: 4}}
	v, _, err := nativeSourceCityEvaluationRange(context.Background(), in, d, program)
	if err != nil || v.Min != 557000 || v.Min != v.Max {
		t.Fatalf("away-center priority = %+v, %v", v, err)
	}
	in.Facts.EnemySquaredDistance = 1
	if _, _, err := nativeSourceCityEvaluationRange(context.Background(), in, d, program); err == nil {
		t.Fatal("SELF city acquired a foreign center")
	}
}
