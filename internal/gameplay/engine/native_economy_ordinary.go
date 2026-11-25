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
	if result == nil || !result.ProductionKnown || !result.HappinessKnown {
		return economicYield{}, ErrNativeEconomyUnavailable
	}
	return economicYield{yield: result.Yield(), franchiseOwnerID: result.FranchiseOwnerID, franchiseLoss: result.FranchiseLoss, grossProduction: result.GrossProduction, grossGold: result.GrossGold, netGold: result.NetGold + result.Wages + result.Upkeep, wages: result.Wages, upkeep: result.Upkeep}, nil
}

func advanceNativeCityEconomy(state *State, city *City, runtime *rules.RuntimeRules, annualContexts ...*nativeAnnualContext) error {
	if nativeCityInfectionEnabled(runtime) {
		if city.NativeEconomy == nil || city.NativeEconomy.Infection == nil {
			return ErrNativeEconomyUnavailable
		}
		if city.NativeEconomy.Infection.BioTurns > 0 || city.NativeEconomy.Infection.NanoTurns > 0 {
			return fmt.Errorf("native active infection requires actual counter/route encounter spread callbacks")
		}
	}
	ctx := context.Background()
	var annual *nativeAnnualContext
	var inspector *NativeEconomicInspector
	var err error
	if len(annualContexts) > 0 && annualContexts[0] != nil {
		annual = annualContexts[0]
		if err := annual.afterProduction(); err != nil {
			return err
		}
		inspector = annual.inspector
		ctx = annual.ctx
	} else {
		inspector, err = newNativeEconomicInspector(*state, runtime, nil)
		if err != nil {
			return err
		}
	}
	if nativePipeline(runtime) {
		if err := advanceNativeCityEcology(state, city, inspector); err != nil {
			return err
		}
	}
	result, err := inspector.City(ctx, city.ID, city.OwnerID, nil, nil)
	if err != nil {
		return err
	}
	if result == nil || !result.ProductionKnown || (!result.HappinessKnown && !(nativePipeline(runtime) && city.NativeEconomy.OwnerTransition)) {
		return ErrNativeEconomyUnavailable
	}
	if nativePipeline(runtime) {
		before := *result
		support, err := applyNativePipelineSupport(state, city, runtime, result.GrossGold, result.Wages, result.Upkeep)
		if err != nil {
			return err
		}
		if inspector.actualSupport == nil {
			inspector.actualSupport = map[string]nativeSupportResult{}
		}
		inspector.actualSupport[city.ID] = support
		defer delete(inspector.actualSupport, city.ID)
		inspector.effects = map[string]nativeEconomicEffects{}
		inspector.state = *state
		result, err = inspector.City(ctx, city.ID, city.OwnerID, nil, nil)
		if err != nil {
			return err
		}
		if result == nil || !result.ProductionKnown || (!result.HappinessKnown && !city.NativeEconomy.OwnerTransition) {
			return ErrNativeEconomyUnavailable
		}
		// Food/production were processed before support sales; science/trade and
		// final happiness consume the ACTUAL surviving buildings instead.
		result.ProducedFood = before.ProducedFood
		result.FoodConsumed = before.FoodConsumed
		result.FoodDelta = before.FoodDelta
		result.GrowthRate = before.GrowthRate
		result.GrossProduction = before.GrossProduction
		result.ProductionKnown = before.ProductionKnown
		result.NetProduction = before.NetProduction
		result.FranchiseLoss = before.FranchiseLoss
		result.Wages = before.Wages
		result.Upkeep = before.Upkeep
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
	if annual != nil && annual.production != nil {
		if production, known := annual.production[city.ID]; known {
			result.GrossProduction = production.GrossProduction
			result.ProductionKnown = production.ProductionKnown
			result.NetProduction = production.NetProduction
			result.FranchiseLoss = production.FranchiseLoss
		}
	}
	social := EconomicSocialSettings{Workday: *nation.Workday, Wages: *nation.Wages, Rations: *nation.Rations}
	firstPass := annual == nil || annual.production == nil
	result.Happiness, result.NextCrime, result.cache, err = inspector.happiness(ctx, *city, *nation, social, gov, effects, result.cache, firstPass)
	if err != nil {
		return err
	}
	if !nativePipeline(runtime) && result.FoodDelta < 0 && result.GrowthRate < 0 && city.StarvationTurns <= 0 {
		return fmt.Errorf("native unprotected starvation signed-debt callbacks unsupported")
	}
	city.Yields = result.Yield()
	city.NativeEconomy = result.State()
	maxFood := float64(runtime.NativeEconomy.Sizes[nativeSizeIndex(runtime.NativeEconomy, city.Population)].MaxSurplusFood)
	city.NativeEconomy.FoodDelta = math.Max(-maxFood, math.Min(result.FoodDelta, maxFood))
	city.Happiness = int(result.Happiness)
	city.CrimePercent = int(result.NextCrime * 100)
	if firstPass {
		consumeNativeHappinessTimers(city)
	}
	if result.FranchiseLoss > 0 && (annual == nil || annual.production == nil) {
		addFranchiseProduction(state, result.FranchiseOwnerID, result.FranchiseLoss)
	}
	if !nativePipeline(runtime) {
		applyCityRiotState(state, city)
	}
	if city.Rioting && !nativePipeline(runtime) {
		city.NativeEconomy.NetProduction = 0
		city.NativeEconomy.NetGold = 0
		city.NativeEconomy.Science = 0
	}
	if nativePipeline(runtime) {
		if err := creditNativeCityIncome(state, city, result); err != nil {
			return err
		}
	}
	advanceTemporaryCityEffects(city)
	if nativePipeline(runtime) {
		return advanceNativePipelinePopulation(ctx, state, city, runtime, result, effects)
	}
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
	if nativePipeline(runtime) {
		if err := preflightNativeCityIncomeReceipts(*state); err != nil {
			return err
		}
	}
	income := map[string]int64{}
	for _, city := range state.Cities {
		if city.NativeEconomy == nil || !city.NativeEconomy.Evaluated {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeCityEconomy(*state, city, runtime); err != nil {
			return err
		}
		cache := city.NativeEconomy
		if nativePipeline(runtime) {
			continue
		}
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
				delta += int64(wonderGoldForPlayerWithRules(*state, player.ID, runtime))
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
	if nativePipeline(runtime) {
		for n := range state.Nations {
			if state.Nations[n].NativeEconomy != nil && state.Nations[n].NativeEconomy.Income != nil {
				state.Nations[n].NativeEconomy.Income.Settled = true
			}
		}
	}
	if err := normalizeNativePipelineWages(state, runtime); err != nil {
		return err
	}
	if nativePipeline(runtime) {
		inspector, err := newNativeEconomicInspector(*state, runtime, nil)
		if err != nil {
			return err
		}
		return refreshNativePipelinePostCityHappiness(state, inspector)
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
