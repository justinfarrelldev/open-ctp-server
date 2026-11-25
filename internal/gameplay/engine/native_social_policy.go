package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSocialPolicySelected(r *rules.RuntimeRules) bool {
	return nativePipeline(r) && r.NativeEconomy.SocialPolicyVersion == rules.NativeSocialPolicyVersion
}

// TradeRouteData::IsBeingPirated629 asks ArmyPool validity, NOT merely a
// nonzero handle. Keep old pin behavior, but a source-social projection cannot
// infer an empty/live pool from missing retained source history.
func nativeEconomicRoutePirated(s State, r *rules.RuntimeRules, army string) (bool, error) {
	if army == "" {
		return false, nil
	}
	if !nativeSocialPolicySelected(r) {
		return true, nil
	}
	if r.NativeArmyRosterVersion != rules.NativeArmyRosterVersion || s.NativeArmyRoster == nil || s.NativeArmyRoster.Version != rules.NativeArmyRosterVersion {
		return false, ErrNativeEconomyUnavailable
	}
	_, valid := armyByID(&s, army)
	return valid, nil
}

// CityData::CalculateGoldFromResources1840 applies only a POSITIVE integer
// wonder percentage, then truncates. Reject source signed32 accumulation UB.
func nativeSocialTradeGold(total int, percent float64) (int, error) {
	if total < 0 || int64(total) > math.MaxInt32 || math.IsNaN(percent) || math.IsInf(percent, 0) || percent != math.Trunc(percent) || percent < math.MinInt32 || percent > math.MaxInt32 {
		return 0, ErrNativeEconomyUnavailable
	}
	if percent <= 0 {
		return total, nil
	}
	extra := math.Trunc(float64(total) * (percent * .01))
	if extra > float64(math.MaxInt32-total) {
		return 0, ErrNativeEconomyUnavailable
	}
	return total + int(extra), nil
}

// SetNativeSocialPolicy is Governor::SetSliders313–363(update_cities=true),
// expressed as one shared ordinary command for either controller. Each city's
// derived economics starts from a fresh owned resource basis (AI015), not the
// prior probe's processed fields. DoSupport/SplitScience/ProcessProduction are
// PROJECTED: no payment, population/year step, stored-food subtraction, income
// credit, franchise transfer, timer decay, or RNG draw is authorized here.
func SetNativeSocialPolicy(ctx context.Context, s *State, actor string, social EconomicSocialSettings) error {
	if ctx == nil || s == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, v := range []int{social.Workday, social.Wages, social.Rations} {
		if v < -2 || v > 2 {
			return ErrNativeEconomyUnavailable
		}
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if !nativeSocialPolicySelected(r) {
		return ErrNativeEconomyUnavailable
	}
	cities, err := SourceActorCityRoster(*s, actor)
	if err != nil {
		return err
	}
	own := map[string]bool{}
	for _, id := range cities {
		own[id] = true
	}
	for _, route := range s.TradeRoutes {
		if !own[route.SourceCityID] {
			continue
		}
		if !nativeTradeEnabled(r) || s.NativeTradeRoutes == nil {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeTradePool(*s, r); err != nil {
			return err
		}
		break
	}
	trial := cloneStateForNormalization(*s)
	nation := nationForID(&trial, nationForPlayer(trial, actor))
	if nation == nil {
		return ErrNativeEconomyUnavailable
	}
	work, wage, food := social.Workday, social.Wages, social.Rations
	nation.Workday, nation.Wages, nation.Rations = &work, &wage, &food
	if len(cities) != 0 {
		// An older forecast profile omitted bio history and assumed healthy
		// production. New source-social effects may not inherit that fallback.
		if !nativeCityInfectionEnabled(r) {
			return ErrNativeEconomyUnavailable
		}
		inspector, err := NewNativeEconomicInspectorContext(ctx, trial)
		if err != nil {
			return err
		}
		// Retain source array order, with fresh canonical-side indexing. No sorted
		// census can repair absent original membership; the roster was proven above.
		indexes := map[string]int{}
		for n, c := range trial.Cities {
			indexes[c.ID] = n
		}
		for _, id := range cities {
			if err := ctx.Err(); err != nil {
				return err
			}
			index, ok := indexes[id]
			if !ok {
				return ErrNativeEconomyUnavailable
			}
			result, err := inspector.City(ctx, id, actor, nil, &social)
			if err != nil {
				return err
			}
			if result == nil || !result.HappinessKnown || !result.ProductionKnown {
				return ErrNativeEconomyUnavailable
			}
			cache := result.State()
			if cache == nil {
				return ErrNativeEconomyUnavailable
			}
			city := &trial.Cities[index]
			// CalculateGrowthRate clamps the same FoodDelta that EatFood derived.
			maxFood := float64(r.NativeEconomy.Sizes[nativeSizeIndex(r.NativeEconomy, city.Population)].MaxSurplusFood)
			cache.FoodDelta = math.Max(-maxFood, math.Min(result.FoodDelta, maxFood))
			city.NativeEconomy = cache
			city.Yields = result.Yield()
			city.Happiness = int(result.Happiness)
			city.CrimePercent = int(result.NextCrime * 100)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*s = trial
	return nil
}
