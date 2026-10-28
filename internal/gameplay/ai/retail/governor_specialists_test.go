package retail

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
)

// Source: Governor::AssignPopulation and CityData::ChangeSpecialists. Literal
// chronology retains food/production/commerce strict-benefit and science-direct
// rules; AI-014 replaces invalid temporary deltas/unaccounted retained counts.
func TestAssignSpecialistsBenefitChronology(t *testing.T) {
	facts := SpecialistFacts{Population: 20, MinimumWorkers: 10, MaximumWorkers: 20, Entertainers: EntertainerBounds{0, 20}, Existing: SpecialistCounts{2, 1, 3, 1, 2}, Available: [5]bool{true, true, true, true, true}}
	rule := SpecialistRule{Fraction: .5, Percent: [5]float64{.2, .4, .4, .5, .5}}
	type probe struct {
		Metric SpecialistMetric
		Counts SpecialistCounts
	}
	var seen []probe
	evaluator := func(_ context.Context, metric SpecialistMetric, counts SpecialistCounts) (float64, error) {
		seen = append(seen, probe{metric, counts})
		switch metric {
		case SpecialistFood:
			return 10 + float64(counts[SpecialistFarmer]), nil
		case SpecialistProduction:
			return 10 - float64(counts[SpecialistLaborer]), nil
		case SpecialistCommerce:
			return 10, nil
		}
		t.Fatal("unexpected forecast")
		return 0, nil
	}
	plan, err := AssignSpecialists(context.Background(), facts, rule, evaluator)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Feasible || plan.Budget != 5 || plan.Workers != 15 || plan.Counts != (SpecialistCounts{1, 2, 0, 1, 1}) {
		t.Fatalf("assignment=%+v", plan)
	}
	want := []probe{{SpecialistFood, SpecialistCounts{1, 0, 0, 0, 0}}, {SpecialistFood, SpecialistCounts{1, 2, 0, 0, 0}}, {SpecialistProduction, SpecialistCounts{1, 2, 0, 0, 0}}, {SpecialistProduction, SpecialistCounts{1, 2, 2, 0, 0}}, {SpecialistCommerce, SpecialistCounts{1, 2, 0, 0, 0}}, {SpecialistCommerce, SpecialistCounts{1, 2, 0, 2, 0}}}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("probe chronology=%+v want %+v", seen, want)
	}
	if facts.Existing != (SpecialistCounts{2, 1, 3, 1, 2}) {
		t.Fatal("assignment changed caller")
	}
}
func TestAssignSpecialistsRetainedCountsAreBudgeted(t *testing.T) {
	// Source equality retains the old farmer count, but does not account for it.
	// AI-014 caps/account it before later roles: no unbudgeted science survives.
	facts := SpecialistFacts{Population: 10, MinimumWorkers: 4, MaximumWorkers: 10, Existing: SpecialistCounts{0, 4, 0, 0, 2}, Available: [5]bool{true, true, true, true, true}}
	rule := SpecialistRule{Fraction: .5, Percent: [5]float64{0, .5, 1, 1, 1}}
	plan, err := AssignSpecialists(context.Background(), facts, rule, func(context.Context, SpecialistMetric, SpecialistCounts) (float64, error) { return 7, nil })
	if err != nil || plan.Counts != (SpecialistCounts{0, 3, 0, 0, 0}) || plan.Budget != 3 || plan.Workers != 7 {
		t.Fatalf("retained budget=%+v %v", plan, err)
	}
}
func TestAssignSpecialistsMinimumSlavesAndUnavailableTypes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		facts    SpecialistFacts
		rule     SpecialistRule
		want     SpecialistCounts
		workers  int64
		feasible bool
	}{
		{"mandatory-entertainer-zero-discretion", SpecialistFacts{Population: 20, MinimumWorkers: 10, MaximumWorkers: 20, Entertainers: EntertainerBounds{3, 5}, Available: [5]bool{true}}, SpecialistRule{}, SpecialistCounts{3}, 17, true},
		{"slaves-reserved", SpecialistFacts{Population: 10, Slaves: 4, MinimumWorkers: 3, MaximumWorkers: 10, Entertainers: EntertainerBounds{1, 2}, Available: [5]bool{true, true}}, SpecialistRule{Fraction: 1, Percent: [5]float64{0, 1}}, SpecialistCounts{1, 2}, 3, true},
		{"unavailable-entertainer", SpecialistFacts{Population: 10, MinimumWorkers: 3, MaximumWorkers: 10, Entertainers: EntertainerBounds{1, 2}}, SpecialistRule{Fraction: 1}, SpecialistCounts{}, 10, false},
		{"conflicting-minima", SpecialistFacts{Population: 4, MinimumWorkers: 3, MaximumWorkers: 4, Entertainers: EntertainerBounds{2, 3}, Available: [5]bool{true}}, SpecialistRule{Fraction: 1}, SpecialistCounts{}, 4, false},
		{"unavailable-new-roles", SpecialistFacts{Population: 10, MinimumWorkers: 4, MaximumWorkers: 3}, SpecialistRule{Fraction: 1, Percent: [5]float64{1, 1, 1, 1, 1}}, SpecialistCounts{}, 10, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := AssignSpecialists(context.Background(), tc.facts, tc.rule, func(_ context.Context, _ SpecialistMetric, c SpecialistCounts) (float64, error) {
				return float64(c[SpecialistFarmer]), nil
			})
			if err != nil || plan.Counts != tc.want || plan.Workers != tc.workers || plan.Feasible != tc.feasible {
				t.Fatalf("assignment=%+v %v", plan, err)
			}
			if plan.Feasible && plan.Workers > tc.facts.MaximumWorkers && plan.IdleWorkers != plan.Workers-tc.facts.MaximumWorkers {
				t.Fatal("unproductive workers not explicit")
			}
		})
	}
}
func TestAssignSpecialistsAdmissionCancellationAndForecastErrors(t *testing.T) {
	good := SpecialistFacts{Population: 10, MaximumWorkers: 10, Available: [5]bool{true, true, true, true, true}}
	rule := SpecialistRule{Fraction: 1, Percent: [5]float64{0, 1}}
	for _, bad := range []SpecialistFacts{{Population: -1}, {Population: math.MaxInt32 + 1}, {Population: 10, Slaves: 11}, {Population: 10, Existing: SpecialistCounts{5, 6}}, {Population: 10, Entertainers: EntertainerBounds{3, 2}}} {
		if _, err := AssignSpecialists(context.Background(), bad, rule, nil); err == nil {
			t.Fatal("invalid facts accepted")
		}
	}
	for _, bad := range []SpecialistRule{{Fraction: -1}, {Fraction: 2}, {Fraction: math.NaN()}, {Percent: [5]float64{math.Inf(1)}}, {Percent: [5]float64{-.1}}} {
		if _, err := AssignSpecialists(context.Background(), good, bad, nil); err == nil {
			t.Fatal("invalid fractions accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AssignSpecialists(ctx, good, rule, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
	if _, err := AssignSpecialists(context.Background(), good, rule, nil); err == nil {
		t.Fatal("missing required forecast accepted")
	}
	for _, evaluator := range []SpecialistEvaluator{func(context.Context, SpecialistMetric, SpecialistCounts) (float64, error) {
		return 0, errors.New("forecast failed")
	}, func(context.Context, SpecialistMetric, SpecialistCounts) (float64, error) { return math.NaN(), nil }} {
		if _, err := AssignSpecialists(context.Background(), good, rule, evaluator); err == nil {
			t.Fatal("invalid forecast accepted")
		}
	}
}
