package retail

import (
	"math"
	"testing"
)

// Purpose: population matching is FIRST matching record and ANDs Top/Bottom;
// build-sequence matching instead uses priority and OR. A Default stops at once.
// Source: Governor::GetMatchingPopAssignment.
func TestGovernorPopulationRuleUsesFirstAndWindowIntersection(t *testing.T) {
	top, bottom := .2, .1
	rules := []PopulationRule{{ID: "both", Criteria: CityProduction, Top: &top, Bottom: &bottom}, {ID: "growth", Criteria: CityGrowth, Bottom: &bottom}, {ID: "default", Criteria: CityDefault}}
	got, err := SelectPopulationRule(rules, CityRanks{Production: .9, Growth: .1})
	if err != nil || got != "growth" {
		t.Fatalf("intersection/first=%q %v", got, err)
	}
	rules[0].Bottom = nil
	got, err = SelectPopulationRule(rules, CityRanks{Production: .9, Growth: .1})
	if err != nil || got != "both" {
		t.Fatalf("first match=%q %v", got, err)
	}
	got, err = SelectPopulationRule(nil, CityRanks{})
	if err != nil || got != "" {
		t.Fatalf("empty rules=%q %v", got, err)
	}
	got, err = SelectPopulationRule(rules[:1], CityRanks{Production: 0})
	if err != nil || got != "both" {
		t.Fatalf("source last-record fallback=%q %v", got, err)
	}
}

// Purpose: ComputeMinMaxEntertainers rounds happiness deltas AWAY from zero,
// then adds existing entertainers and clamps only at zero. Do not replace floor
// of negative fractional delta with ordinary ceil/truncation.
func TestGovernorEntertainerBoundsSourceRounding(t *testing.T) {
	for _, tc := range []struct {
		current          float64
		existing         int64
		minimum, maximum int64
	}{
		{70, 2, 3, 6}, {71, 2, 2, 6}, {71.5, 2, 2, 6}, {72, 2, 1, 5}, {73, 2, 1, 5}, {80, 1, 0, 0},
	} {
		got, err := ComputeEntertainerBounds(EntertainerFacts{Available: true, Happiness: tc.current, Existing: tc.existing, PerSpecialist: 2, RiotLevel: 71, VeryHappy: 78})
		if err != nil || got.Minimum != tc.minimum || got.Maximum != tc.maximum {
			t.Fatalf("happiness=%v bounds=%+v %v want=%d,%d", tc.current, got, err, tc.minimum, tc.maximum)
		}
	}
	got, err := ComputeEntertainerBounds(EntertainerFacts{})
	if err != nil || got.Minimum != 0 || got.Maximum != 0 {
		t.Fatalf("no specialist=%+v %v", got, err)
	}
	if _, err := ComputeEntertainerBounds(EntertainerFacts{Available: true, PerSpecialist: 0}); err == nil {
		t.Fatal("zero happiness division accepted")
	}
}

func TestGovernorMinimumFoodWorkersSourceRingChronology(t *testing.T) {
	// Purpose: strict > food and population break conditions select a ring; use
	// prior max-workers only if its squared radius is positive, then ceil partial
	// utilization. Equal supply continues to next ring, preserving source chronology.
	rings := []FoodWorkerRing{{Population: 2, MaxWorkers: 2, SquaredRadius: 1, PartialFood: 4}, {Population: 6, MaxWorkers: 6, SquaredRadius: 4, FullFood: 4, PartialFood: 8}}
	got, err := ComputeFoodWorkers(6, 6, rings)
	if err != nil || !got.Feasible || got.Count != 3 || got.Ring != 1 {
		t.Fatalf("partial interpolation=%+v %v", got, err)
	}
	got, err = ComputeFoodWorkers(4, 6, rings)
	if err != nil || !got.Feasible || got.Count != 2 || got.Ring != 1 {
		t.Fatalf("strict equal supply=%+v %v", got, err)
	}
	rings[0].SquaredRadius = 0
	got, err = ComputeFoodWorkers(6, 6, rings)
	if err != nil || got.Count != 2 {
		t.Fatalf("zero previous radius=%+v %v", got, err)
	}
}

func TestGovernorFoodWorkersUnavailableAndArithmeticSafety(t *testing.T) {
	// Purpose: absent rings, no partial food or insufficient population cannot
	// produce NaN/Inf -> integer conversion or more workers than actual population.
	got, err := ComputeFoodWorkers(3, 4, nil)
	if err != nil || got.Feasible {
		t.Fatalf("empty radii=%+v %v", got, err)
	}
	got, err = ComputeFoodWorkers(3, 4, []FoodWorkerRing{{Population: 4, MaxWorkers: 4}})
	if err != nil || got.Feasible || got.Count > 4 {
		t.Fatalf("zero food=%+v %v", got, err)
	}
	got, err = ComputeFoodWorkers(0, 4, []FoodWorkerRing{{Population: 4, MaxWorkers: 4}})
	if err != nil || !got.Feasible || got.Count != 0 {
		t.Fatalf("no food required=%+v %v", got, err)
	}
	got, err = ComputeFoodWorkers(100, 1, []FoodWorkerRing{{Population: 4, MaxWorkers: 4, PartialFood: 1}})
	if err != nil || got.Feasible || got.Count > 1 {
		t.Fatalf("impossible food/population=%+v %v", got, err)
	}
	if _, err := ComputeFoodWorkers(math.Inf(1), 4, nil); err == nil {
		t.Fatal("nonfinite consumption accepted")
	}
}
