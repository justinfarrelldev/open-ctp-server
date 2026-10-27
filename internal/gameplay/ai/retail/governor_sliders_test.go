package retail

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

// Purpose: NormalizeSliders clamps expectation-delta, NOT delta itself. Preserve
// flags and all valid source boundaries. Source: Governor::NormalizeSliders.
func TestGovernorSliderNormalizationUsesExpectations(t *testing.T) {
	got, err := NormalizeSliderSettings(SliderSetting{Production: 100, Gold: -100, OptimizeFood: true}, SliderExpectations{Production: 1, Food: -1})
	if err != nil || got.Production != 3 || got.Gold != -2 || got.Food != 0 || !got.OptimizeFood {
		t.Fatalf("normalized=%+v %v", got, err)
	}
	if _, err := NormalizeSliderSettings(SliderSetting{}, SliderExpectations{Production: math.MaxInt64}); err == nil {
		t.Fatal("expectation arithmetic overflow accepted")
	}
}

// Purpose: FitSlidersToCities reduces the focused unhappy positive slider,
// repairs negative failed resource sliders and balances negative sum in
// production/gold/food order. Literal intermediate outcome is (1,0,-1).
func TestGovernorFitSliderSourceAdjustmentOrder(t *testing.T) {
	evaluate := func(_ context.Context, s SliderSetting) (SliderTests, error) {
		return SliderTests{Production: s.Production >= 0, Gold: s.Gold >= -1, Food: s.Food >= -1, Happiness: s.Production <= 1}, nil
	}
	got, found, err := FitSliderSettings(context.Background(), SliderSetting{Production: 2, Gold: -2, Food: -2, OptimizeProduction: true}, SliderExpectations{}, evaluate)
	if err != nil || !found || got.Production != 1 || got.Gold != 0 || got.Food != -1 || !got.OptimizeProduction {
		t.Fatalf("fit=%+v found=%v err=%v", got, found, err)
	}
}

// Purpose: an initially valid minimum returns CHANGED=false and permits best
// search. An adjusted minimum returns true and suppresses that search; failing
// to find any feasible minimum also returns true in the original control flow.
func TestGovernorMinimumSliderReturnChronology(t *testing.T) {
	all := func(context.Context, SliderSetting) (SliderTests, error) {
		return SliderTests{true, true, true, true}, nil
	}
	got, changed, err := MinimumSliderSettings(context.Background(), SliderSetting{}, SliderExpectations{}, all)
	if err != nil || changed || got.Production != 0 {
		t.Fatalf("already valid=%+v %v %v", got, changed, err)
	}
	evaluate := func(_ context.Context, s SliderSetting) (SliderTests, error) {
		return SliderTests{Production: true, Gold: true, Food: true, Happiness: s.Production+s.Gold+s.Food <= -2}, nil
	}
	got, changed, err = MinimumSliderSettings(context.Background(), SliderSetting{}, SliderExpectations{}, evaluate)
	if err != nil || !changed || got.Production != -2 || got.Gold != 0 || got.Food != 0 {
		t.Fatalf("minimum=%+v %v %v", got, changed, err)
	}
	optimized, err := OptimizeSliderSettings(context.Background(), SliderSetting{}, SliderExpectations{}, []SliderPreference{{Production: true, Delta: 2}}, evaluate)
	if err != nil || optimized.Production != -2 {
		t.Fatalf("best search overrode changed minimum=%+v %v", optimized, err)
	}
}

func TestGovernorMinimumSliderLocksFailedResourceDimension(t *testing.T) {
	// Purpose: a negative production setting that fails production is undone and
	// locks that dimension; happiness search moves to gold. Equality tests compare
	// only delta values, never optimize flags. Termination is bounded, not an assert.
	evaluate := func(_ context.Context, s SliderSetting) (SliderTests, error) {
		return SliderTests{Production: s.Production >= 0, Gold: true, Food: true, Happiness: s.Production < 0}, nil
	}
	got, changed, err := MinimumSliderSettings(context.Background(), SliderSetting{}, SliderExpectations{}, evaluate)
	if err != nil || !changed || got.Production != 0 || got.Gold != -2 || !got.OptimizeProduction {
		t.Fatalf("locked minimum=%+v %v %v", got, changed, err)
	}
}

func TestGovernorBestSlidersRestoresLastCompleteSetting(t *testing.T) {
	// Purpose: source tries preferences in order; after a later fit fails, restore
	// the last successful deltas AND flags (source operator= wrongly self-assigns
	// flags). Do not keep a partially failed candidate or search remaining entries.
	evaluate := func(_ context.Context, s SliderSetting) (SliderTests, error) {
		return SliderTests{Production: true, Gold: true, Food: true, Happiness: s.Gold >= 0 && s.Food <= 0}, nil
	}
	got, found, err := BestSliderSettings(context.Background(), SliderSetting{}, SliderExpectations{}, []SliderPreference{{Production: true, Delta: 2}, {Food: true, Delta: 2}, {Gold: true, Delta: 1}}, evaluate)
	if err != nil || !found || got.Production != 1 || got.Gold != 0 || got.Food != -1 || got.OptimizeProduction || got.OptimizeGold || got.OptimizeFood {
		t.Fatalf("last success restore=%+v %v %v", got, found, err)
	}
}

// Purpose: range normalization alone does not bound the source's per-point
// negative-sum repair loop for hostile expectations. Batch equivalent increments
// and detect infeasible repeated states rather than executing billions of steps.
func TestGovernorSliderBalanceIsBoundedForExtremeExpectations(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, _, err := FitSliderSettings(ctx, SliderSetting{}, SliderExpectations{-1000000000, -1000000000, -1000000000}, func(context.Context, SliderSetting) (SliderTests, error) {
			return SliderTests{true, true, true, true}, nil
		})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("infeasible expectations reported successful fit")
		}
	case <-time.After(time.Second):
		t.Fatal("negative-sum balancing was not bounded")
	}
}

// Purpose: batched repair has the SAME ordered increments as the source loop,
// including a partial second dimension and a representable MinInt64 magnitude.
func TestGovernorSliderBatchedBalanceExactBoundaries(t *testing.T) {
	for _, tc := range []struct{ before, after SliderSetting }{
		{SliderSetting{Production: -3, Gold: -2, Food: 1}, SliderSetting{Gold: -1, Food: 1}},
		{SliderSetting{Production: math.MinInt64}, SliderSetting{}},
	} {
		value := tc.before
		changed, err := balanceSliderSum(context.Background(), &value)
		if err != nil || !changed || value != tc.after {
			t.Fatalf("batched balance=%+v %v %v want=%+v", value, changed, err, tc.after)
		}
	}
}

func TestGovernorSliderEvaluatorCancellationAndPurityBoundary(t *testing.T) {
	// Purpose: candidate evaluation is a read-only forecast, never SetSliders plus
	// repeated EatFood/production mutation on the real world. Error/cancellation
	// stops without returning a falsely completed optimization or mutating input.
	initial := SliderSetting{Production: 2, Gold: -2, Food: -2, OptimizeProduction: true}
	sentinel := errors.New("forecast unavailable")
	if _, _, err := FitSliderSettings(context.Background(), initial, SliderExpectations{}, func(context.Context, SliderSetting) (SliderTests, error) { return SliderTests{}, sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("forecast failure=%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := FitSliderSettings(ctx, initial, SliderExpectations{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("slider cancellation=%v", err)
	}
	if initial.Production != 2 || initial.Gold != -2 {
		t.Fatal("optimizer mutated input")
	}
	if _, _, err := BestSliderSettings(context.Background(), SliderSetting{}, SliderExpectations{}, []SliderPreference{{Delta: 1}}, func(context.Context, SliderSetting) (SliderTests, error) {
		return SliderTests{true, true, true, true}, nil
	}); err == nil {
		t.Fatal("undefined slider preference accepted")
	}
}
