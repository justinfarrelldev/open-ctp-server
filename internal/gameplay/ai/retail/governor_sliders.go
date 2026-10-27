package retail

import (
	"context"
	"fmt"
	"math"
)

type SliderSetting struct {
	Production, Gold, Food                         int64
	OptimizeProduction, OptimizeGold, OptimizeFood bool
}
type SliderExpectations struct{ Production, Gold, Food int64 }
type SliderPreference struct {
	Delta                  int64
	Production, Gold, Food bool
}
type SliderTests struct{ Production, Gold, Food, Happiness bool }

func (t SliderTests) all() bool { return t.Production && t.Gold && t.Food && t.Happiness }

// SliderEvaluator must forecast only authorized own-city economics, without
// mutating treasury, food, production, population, RNG or authoritative sliders.
// Flags select search directions, not different economics for identical deltas.
type SliderEvaluator func(context.Context, SliderSetting) (SliderTests, error)

func sameSliderDeltas(a, b SliderSetting) bool {
	return a.Production == b.Production && a.Gold == b.Gold && a.Food == b.Food
}
func NormalizeSliderSettings(setting SliderSetting, expect SliderExpectations) (SliderSetting, error) {
	clamp := func(value, expectation int64) (int64, error) {
		low, err := checkedGovernorAdd(expectation, -2)
		if err != nil {
			return 0, err
		}
		high, err := checkedGovernorAdd(expectation, 2)
		if err != nil {
			return 0, err
		}
		return min(high, max(low, value)), nil
	}
	var err error
	setting.Production, err = clamp(setting.Production, expect.Production)
	if err != nil {
		return SliderSetting{}, err
	}
	setting.Gold, err = clamp(setting.Gold, expect.Gold)
	if err != nil {
		return SliderSetting{}, err
	}
	setting.Food, err = clamp(setting.Food, expect.Food)
	if err != nil {
		return SliderSetting{}, err
	}
	return setting, nil
}

type sliderSearch struct {
	ctx      context.Context
	expect   SliderExpectations
	evaluate SliderEvaluator
	cache    map[[3]int64]SliderTests
}

func newSliderSearch(ctx context.Context, expect SliderExpectations, evaluate SliderEvaluator) (*sliderSearch, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, err
	}
	if evaluate == nil {
		return nil, fmt.Errorf("slider forecast evaluator is required")
	}
	return &sliderSearch{ctx: ctx, expect: expect, evaluate: evaluate, cache: make(map[[3]int64]SliderTests)}, nil
}
func (s *sliderSearch) test(setting SliderSetting) (SliderTests, error) {
	if err := s.ctx.Err(); err != nil {
		return SliderTests{}, err
	}
	key := [3]int64{setting.Production, setting.Gold, setting.Food}
	if tests, ok := s.cache[key]; ok {
		return tests, nil
	}
	tests, err := s.evaluate(s.ctx, setting)
	if err != nil {
		return SliderTests{}, err
	}
	s.cache[key] = tests
	return tests, nil
}
func sliderStep(value *int64, delta int64) error {
	next, err := checkedGovernorAdd(*value, delta)
	if err != nil {
		return err
	}
	*value = next
	return nil
}
func sliderResourceRepair(setting *SliderSetting, tests SliderTests, lock bool) (bool, error) {
	changed := false
	for _, dimension := range []struct {
		delta    *int64
		test     bool
		optimize *bool
	}{{&setting.Production, tests.Production, &setting.OptimizeProduction}, {&setting.Gold, tests.Gold, &setting.OptimizeGold}, {&setting.Food, tests.Food, &setting.OptimizeFood}} {
		if *dimension.delta < 0 && !dimension.test {
			if err := sliderStep(dimension.delta, 1); err != nil {
				return false, err
			}
			if lock {
				*dimension.optimize = true
			}
			changed = true
		}
	}
	return changed, nil
}
func MinimumSliderSettings(ctx context.Context, initial SliderSetting, expect SliderExpectations, evaluate SliderEvaluator) (SliderSetting, bool, error) {
	search, err := newSliderSearch(ctx, expect, evaluate)
	if err != nil {
		return SliderSetting{}, false, err
	}
	return search.minimum(initial)
}
func (s *sliderSearch) minimum(initial SliderSetting) (SliderSetting, bool, error) {
	setting, err := NormalizeSliderSettings(initial, s.expect)
	if err != nil {
		return SliderSetting{}, false, err
	}
	tests, err := s.test(setting)
	if err != nil {
		return SliderSetting{}, false, err
	}
	if tests.all() {
		return setting, false, nil
	}
	original := setting
	found, changed := false, true
	seen := make(map[SliderSetting]bool)
	for !found && changed {
		if seen[setting] {
			return SliderSetting{}, false, fmt.Errorf("minimum slider search does not converge")
		}
		seen[setting] = true
		previous := setting
		tests, err = s.test(setting)
		if err != nil {
			return SliderSetting{}, false, err
		}
		found = tests.all()
		if !tests.Happiness {
			switch {
			case !setting.OptimizeProduction:
				err = sliderStep(&setting.Production, -1)
			case !setting.OptimizeGold:
				err = sliderStep(&setting.Gold, -1)
			case !setting.OptimizeFood:
				err = sliderStep(&setting.Food, -1)
			}
			if err != nil {
				return SliderSetting{}, false, err
			}
		}
		if _, err := sliderResourceRepair(&setting, tests, true); err != nil {
			return SliderSetting{}, false, err
		}
		setting, err = NormalizeSliderSettings(setting, s.expect)
		if err != nil {
			return SliderSetting{}, false, err
		}
		changed = !sameSliderDeltas(setting, previous) // source equality intentionally ignores flags
	}
	tests, err = s.test(setting)
	if err != nil {
		return SliderSetting{}, false, err
	}
	if !tests.all() {
		return setting, true, nil
	}
	return setting, !sameSliderDeltas(setting, original), nil
}
func FitSliderSettings(ctx context.Context, initial SliderSetting, expect SliderExpectations, evaluate SliderEvaluator) (SliderSetting, bool, error) {
	search, err := newSliderSearch(ctx, expect, evaluate)
	if err != nil {
		return SliderSetting{}, false, err
	}
	return search.fit(initial)
}
func (s *sliderSearch) fit(initial SliderSetting) (SliderSetting, bool, error) {
	setting, err := NormalizeSliderSettings(initial, s.expect)
	if err != nil {
		return SliderSetting{}, false, err
	}
	found, changed := false, true
	seen := make(map[SliderSetting]bool)
	for !found && changed {
		if seen[setting] {
			return SliderSetting{}, false, fmt.Errorf("slider fit does not converge")
		}
		seen[setting] = true
		tests, err := s.test(setting)
		if err != nil {
			return SliderSetting{}, false, err
		}
		found = tests.all()
		changed = false
		if !tests.Happiness {
			switch {
			case setting.OptimizeProduction && setting.Production > 0:
				err = sliderStep(&setting.Production, -1)
				changed = true
			case setting.OptimizeGold && setting.Gold > 0:
				err = sliderStep(&setting.Gold, -1)
				changed = true
			case setting.OptimizeFood && setting.Food > 0:
				err = sliderStep(&setting.Food, -1)
				changed = true
			}
			if err != nil {
				return SliderSetting{}, false, err
			}
		}
		repaired, err := sliderResourceRepair(&setting, tests, false)
		if err != nil {
			return SliderSetting{}, false, err
		}
		changed = changed || repaired
		balanced, err := balanceSliderSum(s.ctx, &setting)
		if err != nil {
			return SliderSetting{}, false, err
		}
		if balanced {
			changed = true
			found = false
		}
		normalized, err := NormalizeSliderSettings(setting, s.expect)
		if err != nil {
			return SliderSetting{}, false, err
		}
		if !sameSliderDeltas(normalized, setting) {
			found = false
			changed = true
		}
		setting = normalized
	}
	return setting, found, nil
}

// Batch the source's unit increments, preserving dimension priority exactly.
// Magnitudes use unsigned arithmetic so even MinInt64 is handled without an
// overflowing negation; at most three dimensions are visited.
func balanceSliderSum(ctx context.Context, setting *SliderSetting) (bool, error) {
	sum, err := checkedGovernorAdd(setting.Production, setting.Gold)
	if err != nil {
		return false, err
	}
	sum, err = checkedGovernorAdd(sum, setting.Food)
	if err != nil {
		return false, err
	}
	if sum >= 0 {
		return false, nil
	}
	for _, delta := range []*int64{&setting.Production, &setting.Gold, &setting.Food} {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if *delta >= 0 || sum >= 0 {
			continue
		}
		magnitude := uint64(-(*delta + 1)) + 1
		deficit := uint64(-(sum + 1)) + 1
		step := min(magnitude, deficit)
		if step > math.MaxInt64 {
			*delta = 0
			sum = 0
		} else {
			*delta, err = checkedGovernorAdd(*delta, int64(step))
			if err != nil {
				return false, err
			}
			sum, err = checkedGovernorAdd(sum, int64(step))
			if err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

func BestSliderSettings(ctx context.Context, initial SliderSetting, expect SliderExpectations, preferences []SliderPreference, evaluate SliderEvaluator) (SliderSetting, bool, error) {
	search, err := newSliderSearch(ctx, expect, evaluate)
	if err != nil {
		return SliderSetting{}, false, err
	}
	return search.best(initial, preferences)
}
func (s *sliderSearch) best(initial SliderSetting, preferences []SliderPreference) (SliderSetting, bool, error) {
	setting, err := NormalizeSliderSettings(initial, s.expect)
	if err != nil {
		return SliderSetting{}, false, err
	}
	last := setting
	any := false
	for _, preference := range preferences {
		if err := s.ctx.Err(); err != nil {
			return SliderSetting{}, false, err
		}
		inverse, err := checkedGovernorSubtract(0, preference.Delta)
		if err != nil {
			return SliderSetting{}, false, err
		}
		var focus int
		switch {
		case preference.Production:
			focus = 0
			setting.OptimizeProduction = true
			setting.Production = preference.Delta
			if setting.Gold <= 0 {
				setting.Gold = inverse
			}
			if setting.Food <= 0 {
				setting.Food = inverse
			}
		case preference.Gold:
			focus = 1
			setting.OptimizeGold = true
			setting.Gold = preference.Delta
			if setting.Production <= 0 {
				setting.Production = inverse
			}
			if setting.Food <= 0 {
				setting.Food = inverse
			}
		case preference.Food:
			focus = 2
			setting.OptimizeFood = true
			setting.Food = preference.Delta
			if setting.Production <= 0 {
				setting.Production = inverse
			}
			if setting.Gold <= 0 {
				setting.Gold = inverse
			}
		default:
			return SliderSetting{}, false, fmt.Errorf("slider preference has no dimension")
		}
		var found bool
		setting, found, err = s.fit(setting)
		if err != nil {
			return SliderSetting{}, false, err
		}
		switch focus {
		case 0:
			setting.OptimizeProduction = false
		case 1:
			setting.OptimizeGold = false
		case 2:
			setting.OptimizeFood = false
		}
		if found {
			last = setting
			any = true
		} else {
			setting = last
			break
		}
	}
	return setting, any, nil
}
func OptimizeSliderSettings(ctx context.Context, initial SliderSetting, expect SliderExpectations, preferences []SliderPreference, evaluate SliderEvaluator) (SliderSetting, error) {
	search, err := newSliderSearch(ctx, expect, evaluate)
	if err != nil {
		return SliderSetting{}, err
	}
	minimum, changed, err := search.minimum(initial)
	if err != nil {
		return SliderSetting{}, err
	}
	if changed {
		return minimum, nil
	}
	best, _, err := search.best(minimum, preferences)
	return best, err
}
