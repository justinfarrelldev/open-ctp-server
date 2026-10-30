package retail

import (
	"context"
	"sort"
	"testing"
)

// Mathematical source-contract oracle, not an independently executed retail
// binary: stable birth ties are the declared portable deviation.
func TestPublicWorksBoundedHeapMatchesOrderedEvaluationAndStrictPrefix(t *testing.T) {
	ctx := context.Background()
	for code := 0; code < 81; code++ {
		n := code
		goals := make([]PublicWorksGoal, 4)
		for k := range goals {
			goals[k] = PublicWorksGoal{TileID: "cell", ImprovementID: "imp", Utility: float64(n%3) - 1, Cost: int64(k % 3)}
			n /= 3
		}
		for count := 0; count <= 6; count++ {
			for materials := int64(0); materials < 9; materials++ {
				ordered := append([]PublicWorksGoal(nil), goals...)
				sort.SliceStable(ordered, func(a, b int) bool { return ordered[a].Utility > ordered[b].Utility })
				expected := []PublicWorksGoal{}
				spent := int64(0)
				for _, goal := range ordered[:min(count, len(ordered))] {
					if spent+goal.Cost >= materials-1 {
						break
					}
					expected = append(expected, goal)
					spent += goal.Cost
				}
				plan, err := SelectPublicWorks(ctx, goals, materials, 1, count)
				if err != nil || plan.Spent != spent || len(plan.Goals) != len(expected) {
					t.Fatalf("source selection/prefix mismatch %d/%d/%d: %+v/%v", code, count, materials, plan, err)
				}
				for k := range expected {
					if plan.Goals[k] != expected[k] {
						t.Fatal("bounded heap changed birth tie or utility ordering")
					}
				}
			}
		}
	}
}
func TestPublicWorksTopKAllocationsDoNotGrowWithCandidatePopulation(t *testing.T) {
	makeGoals := func(n int) []PublicWorksGoal {
		goals := make([]PublicWorksGoal, n)
		for k := range goals {
			goals[k] = PublicWorksGoal{TileID: "cell", ImprovementID: "road", Utility: float64(k % 5), Cost: 1}
		}
		return goals
	}
	small, large := makeGoals(100), makeGoals(100000)
	count := func(goals []PublicWorksGoal) float64 {
		return testing.AllocsPerRun(3, func() {
			plan, err := SelectPublicWorks(context.Background(), goals, 100, 0, 4)
			if err != nil || len(plan.Goals) != 4 {
				t.Fatal(err)
			}
		})
	}
	if a, b := count(small), count(large); a != b {
		t.Fatalf("top-K allocated by whole candidate population: %v -> %v", a, b)
	}
}
