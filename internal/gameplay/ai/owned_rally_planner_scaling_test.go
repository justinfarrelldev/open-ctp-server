package ai

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestOwnedRallyPlannerSparseMillionCellQueriesRemainOwnedAndConcurrent(t *testing.T) {
	input := ownedRallyPlannerFixture()
	input.Projection.World.Width = 1_000_000
	planner, err := NewOwnedRallyPlanner(context.Background(), input.Projection)
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for index := 0; index < 8; index++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for query := 0; query < 20; query++ {
				result, err := planner.Assess(context.Background(), []string{"unit:a", "unit:b"}, "t3", retail.GoalStrengthObservation{})
				if err != nil || !result.Allowed.Known || !result.Allowed.Value || result.Observation.Assessment.Work > 24 {
					t.Error("sparse huge-map query scanned the map/used missing geography")
					return
				}
				*result.Observation.Agents[0].MinimumMovement = 999
			}
		}()
	}
	workers.Wait()
	result, err := planner.Assess(context.Background(), []string{"unit:a", "unit:b"}, "t3", retail.GoalStrengthObservation{})
	if err != nil || *result.Observation.Agents[0].MinimumMovement == 999 {
		t.Fatal("concurrent caller changed prepared own current movement")
	}
}
func BenchmarkPreparedOwnedRallyEligibility(b *testing.B) {
	for _, width := range []int{4, 1_000_000} {
		b.Run(fmt.Sprintf("public-cells-%d", width), func(b *testing.B) {
			input := ownedRallyPlannerFixture()
			input.Projection.World.Width = width
			planner, err := NewOwnedRallyPlanner(context.Background(), input.Projection)
			if err != nil {
				b.Fatal(err)
			}
			ids := []string{"unit:a", "unit:b"}
			b.ReportAllocs()
			b.ResetTimer()
			for index := 0; index < b.N; index++ {
				if _, err := planner.Assess(context.Background(), ids, "t3", retail.GoalStrengthObservation{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
