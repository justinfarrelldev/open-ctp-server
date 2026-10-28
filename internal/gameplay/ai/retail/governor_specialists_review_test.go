package retail

import (
	"context"
	"errors"
	"testing"
)

func TestSpecialistAssignmentConservesPopulation(t *testing.T) {
	// Already-green review invariant: all five categories, mandatory entertainers,
	// reserved slaves and minimum workers must share actual population/budget.
	for population := int64(0); population <= 20; population++ {
		for slaves := int64(0); slaves <= population; slaves++ {
			for minimum := int64(0); minimum <= population+1; minimum++ {
				facts := SpecialistFacts{Population: population, Slaves: slaves, MinimumWorkers: minimum, MaximumWorkers: population / 2, Entertainers: EntertainerBounds{1, 3}, Available: [5]bool{true, true, true, true, true}}
				plan, err := AssignSpecialists(context.Background(), facts, SpecialistRule{Fraction: .7, Percent: [5]float64{.2, .4, .4, .4, .4}}, func(_ context.Context, _ SpecialistMetric, counts SpecialistCounts) (float64, error) {
					sum := int64(0)
					for _, count := range counts {
						sum += count
					}
					return float64(sum), nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if !plan.Feasible {
					continue
				}
				sum := int64(0)
				for _, count := range plan.Counts {
					if count < 0 {
						t.Fatal("negative count")
					}
					sum += count
				}
				if sum > plan.Budget || sum+plan.Workers+slaves != population || plan.Workers < minimum || plan.Counts[SpecialistEntertainer] < 1 {
					t.Fatalf("population not conserved: facts=%+v plan=%+v", facts, plan)
				}
			}
		}
	}
}
func TestSpecialistEvaluatorCannotMutatePlanAndCancellationDiscardsProbe(t *testing.T) {
	facts := SpecialistFacts{Population: 10, MaximumWorkers: 10, Available: [5]bool{false, true}}
	rule := SpecialistRule{Fraction: .5, Percent: [5]float64{0, 1}}
	plan, err := AssignSpecialists(context.Background(), facts, rule, func(_ context.Context, _ SpecialistMetric, counts SpecialistCounts) (float64, error) {
		food := counts[SpecialistFarmer]
		counts[SpecialistEntertainer] = 99
		return float64(food), nil
	})
	if err != nil || plan.Counts != (SpecialistCounts{0, 5}) {
		t.Fatalf("forecast aliased accepted counts: %+v %v", plan, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err = AssignSpecialists(ctx, facts, rule, func(context.Context, SpecialistMetric, SpecialistCounts) (float64, error) { cancel(); return 100, nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled forecast reported success: %v", err)
	}
}
