package engine

import (
	"context"
	"fmt"
	"math"
)

func refreshNativePipelineHappiness(state *State, i *NativeEconomicInspector, city *City, first bool) error {
	nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
	if nation == nil || nation.Workday == nil || nation.Wages == nil || nation.Rations == nil || city.NativeEconomy == nil {
		return ErrNativeEconomyUnavailable
	}
	var g map[string]float64
	for _, government := range i.runtime.NativeEconomy.Governments {
		if government.ID == nation.GovernmentID {
			g = government.Values
			break
		}
	}
	if g == nil {
		return ErrNativeEconomyUnavailable
	}
	effects, err := i.cityEffects(*city, *nation)
	if err != nil {
		return err
	}
	social := EconomicSocialSettings{Workday: *nation.Workday, Wages: *nation.Wages, Rations: *nation.Rations}
	happy, crime, cache, err := i.happiness(context.Background(), *city, *nation, social, g, effects, *city.NativeEconomy, first)
	if err != nil {
		return err
	}
	cache.Happiness = happy
	cache.Crime = crime
	city.NativeEconomy = cloneNativeCityEconomy(&cache)
	city.Happiness = int(happy)
	city.CrimePercent = int(crime * 100)
	if first {
		consumeNativeHappinessTimers(city)
	}
	return nil
}
func (c *nativeAnnualContext) prepareProduction(ids []string) error {
	c.production = map[string]NativeCityEconomicResult{}
	c.collected = map[string]Yield{}
	for _, player := range c.state.Players {
		if c.actor != "" && player.ID != c.actor {
			continue
		}
		if _, err := beginNativePlayerIncome(c.state, player.ID); err != nil {
			return err
		}
	}
	// ALL first-pass city happiness/crime/riot callbacks precede ANY production.
	for _, id := range ids {
		city, known := cityByID(*c.state, id)
		if !known {
			continue
		}
		if err := refreshNativePipelineHappiness(c.state, c.inspector, city, true); err != nil {
			return err
		}
		city.Rioting = false
		happy := city.NativeEconomy.Happiness
		level := c.inspector.runtime.NativeEconomy.Constants.RiotLevel
		if happy < float64(level) {
			if c.state.RetailRNG == nil {
				return fmt.Errorf("native riot requires actual global RNG")
			}
			difficulty := c.inspector.runtime.DifficultyEffects()
			if difficulty == nil {
				return ErrNativeEconomyUnavailable
			}
			city.Rioting = float64(c.state.RetailRNG.Next(100)) < (float64(level)-happy)*difficulty.RiotChance
		}
	}
	return c.collectProductionAndPay(ids, true)
}

// Shared CollectResources/ProcessProduction/federal-payment body. The typed
// source event has ALREADY run every first-pass city callback; never rerun those
// or start a second income/year context here.
func (c *nativeAnnualContext) collectProductionAndPay(ids []string, allowBudgetDeath bool) error {
	if c.production == nil {
		c.production = map[string]NativeCityEconomicResult{}
	} else {
		clear(c.production)
	}
	if c.collected == nil {
		c.collected = map[string]Yield{}
	} else {
		clear(c.collected)
	}
	c.totalProduction = 0
	for _, id := range ids {
		city, known := cityByID(*c.state, id)
		if !known {
			continue
		}
		workers, err := conservedPopulation(*city, city.Specialists)
		if err != nil {
			return err
		}
		if err := c.collectCityGoods(city, workers-city.Specialists["POP_SLAVE"]); err != nil {
			return err
		}
		basis, err := c.inspector.collect(c.ctx, *city, workers-city.Specialists["POP_SLAVE"])
		if err != nil {
			return err
		}
		c.collected[id] = basis
		result, err := c.inspector.City(c.ctx, id, city.OwnerID, nil, nil)
		if err != nil {
			return err
		}
		if result == nil || !result.ProductionKnown {
			return ErrNativeEconomyUnavailable
		}
		c.production[id] = *result
		c.totalProduction += int64(result.NetProduction)
		if !allowBudgetDeath && (c.totalProduction < math.MinInt32 || c.totalProduction > math.MaxInt32) {
			return fmt.Errorf("source total production exceeds int32")
		}
		city.Yields = result.Yield()
		city.NativeEconomy.GrossProduction = result.GrossProduction
		city.NativeEconomy.ProductionKnown = result.ProductionKnown && nativeCityInfectionEnabled(c.inspector.runtime)
		if result.FranchiseLoss > 0 {
			addFranchiseProduction(c.state, result.FranchiseOwnerID, result.FranchiseLoss)
		}
	}
	// Source BeginTurnProduction pays readiness/franchises BEFORE TryToBuild;
	// newborn units do not retroactively enter this year's support roster.
	if nativeMaterialEnabled(c.inspector.runtime) {
		if c.actor == "" {
			return fmt.Errorf("native retained readiness requires actual own player callback")
		}
		if !allowBudgetDeath {
			nation := nationForID(c.state, nationForPlayer(*c.state, c.actor))
			ledger, _, _, err := nativeMaterialForActor(*c.state, c.actor)
			if err != nil {
				return err
			}
			if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
				return ErrNativeEconomyUnavailable
			}
			cost, err := nativeReadinessIntegerCost(ledger.Cost, false)
			if err != nil {
				return err
			}
			if !nation.NativeEconomy.CapitalIdentity.FirstCity && int64(cost) > c.totalProduction+int64(nation.FranchiseProduction) {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
		}
		if err := applyNativeReadinessSupport(c.ctx, c.state, c.actor, ids, c.inspector.runtime); err != nil {
			return err
		}
	} else {
		if c.actor != "" {
			nation := nationForID(c.state, nationForPlayer(*c.state, c.actor))
			if nation == nil {
				return ErrNativeEconomyUnavailable
			}
			total := 0
			for _, id := range ids {
				if city, known := cityByID(*c.state, id); known {
					total += city.Yields.Production
				}
			}
			if (len(ids) > 0 || nation.MaxCityCount > 0) && readinessSupportCost(*c.state, *nation, playerIDsForNation(*c.state, nation.ID), c.inspector.runtime) > total+nation.FranchiseProduction {
				return fmt.Errorf("native readiness loss requires actual physical actor-unit order")
			}
		}
		applyReadinessSupportTaxOrdered(c.state, c.inspector.runtime, ids, c.actor)
	}
	for _, id := range ids {
		if city, known := cityByID(*c.state, id); known {
			value := c.production[id]
			value.NetProduction = city.Yields.Production
			if city.Rioting {
				value.NetProduction = 0
			}
			c.production[id] = value
		}
	}
	c.rebuildUnits()
	return nil
}
func refreshNativePipelinePostCityHappiness(state *State, runtimeInspector *NativeEconomicInspector, actors ...string) error {
	ids, err := nativePipelineCityOrder(*state, actors...)
	if err != nil {
		return err
	}
	runtimeInspector.state = *state
	if len(actors) == 0 {
		runtimeInspector.state.Phase.Turn = nativeActualIncomeYear(*state)
	}
	runtimeInspector.effects = map[string]nativeEconomicEffects{}
	for _, id := range ids {
		city, known := cityByID(*state, id)
		if !known {
			continue
		}
		if err := refreshNativePipelineHappiness(state, runtimeInspector, city, false); err != nil {
			return err
		}
	}
	return nil
}
