package engine

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestHistoricalExploreGoalEquality(t *testing.T) {
	// Fail on schema growth until every new field has a comparison.
	for _, shape := range []struct {
		value  any
		fields string
	}{
		{NativeSourceExploreDecision{}, "Version MapCallback Strategy HomeX HomeY Priority NeededWitness Estimated"},
		{rules.OriginalAIRetainedStrategy{}, "Version CatalogHash Base Overlays"},
	} {
		typ := reflect.TypeOf(shape.value)
		var names []string
		for i := 0; i < typ.NumField(); i++ {
			names = append(names, typ.Field(i).Name)
		}
		if strings.Join(names, " ") != shape.fields {
			t.Fatalf("extend equality for %s: %v", typ, names)
		}
	}
	makeGoals := func() []NativeSourceGoal {
		goals := make([]NativeSourceGoal, 392)
		for i := range goals {
			goals[i] = NativeSourceGoal{Sequence: uint64(i + 1), TypeID: "GOAL_EXPLORE", Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{HomeY: i, Strategy: rules.OriginalAIRetainedStrategy{Overlays: []string{"a", "b"}}}}}
		}
		return goals
	}
	a, b := makeGoals(), makeGoals()
	check := func() {
		t.Helper()
		if equalHistoricalGoals(a, b) != reflect.DeepEqual(a, b) {
			t.Fatal("historical goal comparison differs from oracle")
		}
	}
	check()
	if n := testing.AllocsPerRun(4, func() {
		if !equalHistoricalGoals(a, b) {
			t.Fatal("unequal")
		}
	}); n != 0 {
		t.Fatalf("allocated %.0f times for scalar exploration history", n)
	}
	g := &b[len(b)-1]
	g.Evaluation.Explore.Strategy.Overlays = slices.Clone(g.Evaluation.Explore.Strategy.Overlays)
	g.Evaluation.Explore.Strategy.Overlays[1] = "c"
	check()
	g.Evaluation.Explore.Strategy.Overlays[1] = "b"
	g.Evaluation.Explore.MapCallback.FrameGeneration++
	check()
	g.Evaluation.Explore.MapCallback.FrameGeneration--
	g.Evaluation.Hut = &NativeSourceHutDecision{}
	check()
	a[len(a)-1].Evaluation.Hut = &NativeSourceHutDecision{}
	check()
	if equalHistoricalGoals(nil, []NativeSourceGoal{}) {
		t.Fatal("flattened nil goals")
	}
}
