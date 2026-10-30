package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeEconomicYield(state State, city City, runtime *rules.RuntimeRules) (economicYield, error) {
	inspector, err := newNativeEconomicInspector(state, runtime, nil)
	if err != nil {
		return economicYield{}, err
	}
	result, err := inspector.City(context.Background(), city.ID, city.OwnerID, city.Specialists, nil)
	if err != nil {
		return economicYield{}, err
	}
	if result == nil || !result.HappinessKnown {
		return economicYield{}, ErrNativeEconomyUnavailable
	}
	return economicYield{yield: result.Yield(), franchiseOwnerID: result.FranchiseOwnerID, franchiseLoss: result.FranchiseLoss, grossProduction: result.GrossProduction, grossGold: result.GrossGold, netGold: result.NetGold + result.Wages + result.Upkeep, wages: result.Wages, upkeep: result.Upkeep}, nil
}

func advanceNativeCityEconomy(state *State, city *City, runtime *rules.RuntimeRules) error {
	inspector, err := newNativeEconomicInspector(*state, runtime, nil)
	if err != nil {
		return err
	}
	result, err := inspector.City(context.Background(), city.ID, city.OwnerID, nil, nil)
	if err != nil {
		return err
	}
	if result == nil || !result.HappinessKnown {
		return ErrNativeEconomyUnavailable
	}
	nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
	if nation == nil {
		return ErrNativeEconomyUnavailable
	}
	var gov map[string]float64
	for _, g := range runtime.NativeEconomy.Governments {
		if g.ID == nation.GovernmentID {
			gov = g.Values
			break
		}
	}
	effects, err := inspector.cityEffects(*city, *nation)
	if err != nil {
		return err
	}
	social := EconomicSocialSettings{Workday: *nation.Workday, Wages: *nation.Wages, Rations: *nation.Rations}
	result.Happiness, result.NextCrime, result.cache, err = inspector.happiness(context.Background(), *city, *nation, social, gov, effects, result.cache, true)
	if err != nil {
		return err
	}
	if result.FoodDelta < 0 && result.GrowthRate < 0 && city.StarvationTurns <= 0 {
		return fmt.Errorf("native unprotected starvation signed-debt callbacks unsupported")
	}
	city.Yields = result.Yield()
	city.NativeEconomy = result.State()
	maxFood := float64(runtime.NativeEconomy.Sizes[nativeSizeIndex(runtime.NativeEconomy, city.Population)].MaxSurplusFood)
	city.NativeEconomy.FoodDelta = math.Max(-maxFood, math.Min(result.FoodDelta, maxFood))
	city.Happiness = int(result.Happiness)
	city.CrimePercent = int(result.NextCrime * 100)
	if result.FranchiseLoss > 0 {
		addFranchiseProduction(state, result.FranchiseOwnerID, result.FranchiseLoss)
	}
	applyCityRiotState(state, city)
	if city.Rioting {
		city.NativeEconomy.NetProduction = 0
		city.NativeEconomy.NetGold = 0
		city.NativeEconomy.Science = 0
	}
	advanceTemporaryCityEffects(city)
	// GrowOrStarve owns a 10,000-person fractional population accumulator. Never
	// run the legacy food-store threshold growth on the native pin as well.
	rate := result.GrowthRate
	if result.FoodDelta < 0 && rate < 0 && city.StarvationTurns > 0 {
		city.StarvationTurns--
		return nil
	}
	if result.FoodDelta >= 0 {
		city.StarvationTurns = cityStarvationProtection(*state, *city)
	}
	partial := city.NativeEconomy.PartialPopulation + rate
	previous := city.Population
	if partial >= 10000 {
		city.Population++
		partial -= 10000
	}
	if partial < 0 || partial >= 10000 {
		return fmt.Errorf("native population accumulator out of range")
	}
	city.NativeEconomy.PartialPopulation = partial
	if city.Population != previous {
		recordAICityPopulation(state, *city, previous)
	}
	return nil
}
func nativeSizeIndex(profile *rules.RuntimeNativeEconomy, population int) int {
	for n, size := range profile.Sizes {
		if population <= size.Population {
			return n
		}
	}
	return len(profile.Sizes) - 1
}

// Ordinary shared native treasury consumes the exact DoSupport -> SplitScience
// -> CollectOtherTrade result ONCE. No legacy re-split, private AI wallet or
// rank-dependent bonus is involved. Incoming conversion is an actual ordinary
// transfer here, never an omniscient AI forecast of foreign city output.
func advanceNativeTreasury(state *State, runtime *rules.RuntimeRules) error {
	income := map[string]int64{}
	for _, city := range state.Cities {
		if city.NativeEconomy == nil || !city.NativeEconomy.Evaluated {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeCityEconomy(*state, city, runtime); err != nil {
			return err
		}
		cache := city.NativeEconomy
		income[nationForPlayer(*state, city.OwnerID)] += int64(cache.NetGold)
		if cache.ConvertedGold > 0 && cache.ConvertedToPlayerID != "" {
			recipient := nationForPlayer(*state, cache.ConvertedToPlayerID)
			if recipient == "" {
				return fmt.Errorf("native conversion recipient unavailable")
			}
			income[recipient] += int64(cache.ConvertedGold)
		}
	}
	for n := range state.Nations {
		nation := &state.Nations[n]
		delta := income[nation.ID]
		for _, player := range state.Players {
			if player.NationID == nation.ID {
				delta += int64(wonderGoldForPlayer(*state, player.ID))
				delta += int64(piracyGoldForPlayer(*state, player.ID, runtime))
			}
		}
		delta -= int64(unitUpkeepForNation(*state, nation.ID))
		next := int64(nation.Gold) + delta
		if next < 0 {
			return fmt.Errorf("native treasury bankruptcy/sale callbacks unsupported")
		}
		if next > math.MaxInt32 {
			return fmt.Errorf("native treasury exceeds source range")
		}
		nation.Gold = int(next)
	}
	return nil
}
func nativeResearchRate(state State, nation Nation) int {
	total := int64(0)
	for _, city := range state.Cities {
		if nationForPlayer(state, city.OwnerID) == nation.ID && city.NativeEconomy != nil {
			total += int64(city.NativeEconomy.Science)
		}
	}
	return int(total)
}
