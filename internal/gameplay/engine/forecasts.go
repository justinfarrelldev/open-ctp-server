package engine

import (
	"context"
	"fmt"
)

// Forecast is a constant-current-economy display estimate, not a promised future
// outcome. Growth, losses, future orders and other players' decisions may change
// it. A nil turns value is NOT zero: inspect Status for stalled/unavailable cases.
type Forecast struct {
	Revision   int64  `json:"revision"`
	Status     string `json:"status"`
	Rate       *int   `json:"rate,omitempty"`
	Turns      *int   `json:"turns,omitempty"`
	Assumption string `json:"assumption"`
}

func newForecast(revision int64) *Forecast {
	return &Forecast{Revision: revision, Status: "unavailable", Assumption: "constant-current-economy"}
}

func finishForecast(result *Forecast, remaining, rate int) *Forecast {
	result.Rate = &rate
	if remaining <= 0 {
		turns := 0
		result.Turns = &turns
		result.Status = "completed"
		return result
	}
	if rate <= 0 {
		result.Status = "stalled"
		return result
	}
	turns := turnsAtRate(remaining, rate)
	result.Turns = &turns
	result.Status = "estimated"
	return result
}

// Both work and rate must be positive. Using a remainder avoids overflow.
func turnsAtRate(work, rate int) int {
	turns := work / rate
	if work%rate != 0 {
		turns++
	}
	return turns
}

// allocateProduction is shared with execution so integer public-works rounding
// cannot drift between the displayed production rate and the next engine step.
func allocateProduction(production, percent int) (net, works int) {
	if production <= 0 {
		return production, 0
	}
	works = production * percent / 100
	if works > production {
		works = production
	}
	return production - works, works
}

// Production estimates only the owned queue head using the effective engine
// economy, completed improvements, injunction and public-works allocation.
func (i *Inspector) Production(cityID, actor string) *Forecast {
	city, ok := cityByID(i.state, cityID)
	if !ok || city.OwnerID != actor {
		return nil
	}
	result := newForecast(i.state.Revision)
	if len(city.Queue) == 0 {
		result.Status = "no-target"
		return result
	}
	item := city.Queue[0]
	if item.Kind == ProductionCapitalization || item.Kind == ProductionInfrastructure {
		result.Status = "continuous"
		return result
	}
	nation := nationForID(&i.state, nationForPlayer(i.state, actor))
	rate, known := i.effectiveProductionRate(*city, actor, nation)
	if !known {
		return result
	}
	cost, known := observableProductionCost(i.state, actor, item, i.runtime)
	if !known {
		return result
	}
	if ownerProductionCadence(i.runtime) && (city.PaidRush != nil || city.StoredProduction >= cost) {
		if hasEffect(city.Effects, EffectInjunction) {
			return finishForecast(result, 1, 0)
		}
		turns := 1
		result.Status, result.Assumption, result.Rate, result.Turns = "awaiting-owner-begin", "next-owner-begin", &rate, &turns
		return result
	}
	return finishForecast(result, cost-city.StoredProduction, rate)
}

// Research evaluates only the owner's current city yields in an isolated
// slice, then calls the execution research-rate helper. It never advances turns,
// reassigns specialists, mutates policy or predicts foreign decisions.
func (i *Inspector) Research(actor string) *Forecast {
	nation := nationForID(&i.state, nationForPlayer(i.state, actor))
	if nation == nil {
		return nil
	}
	result := newForecast(i.state.Revision)
	if nation.ResearchTargetID == "" {
		result.Status = "no-target"
		return result
	}
	if i.runtime == nil {
		return result
	}
	advance, ok := i.runtime.Advance(nation.ResearchTargetID)
	if !ok {
		return result
	}
	rate, err := i.currentResearchRate(actor)
	if err != nil {
		return result
	}
	return finishForecast(result, researchCost(i.state, *nation, advance, i.runtime)-nation.ResearchProgress, rate)
}

// One immutable inspection root, one current scalar yield per city. Neither
// candidate populations/social settings nor year execution may use this memo.
// Recheck ownership BEFORE lookup; a prior owner's query grants no authority.
func (i *Inspector) currentCityYield(cityID, actor string) (Yield, error) {
	city, known := cityByID(i.state, cityID)
	if !known || city.OwnerID != actor {
		return Yield{}, fmt.Errorf("current yield requires owned city")
	}
	i.currentYieldsMu.Lock()
	cached, known := i.currentYields[cityID]
	i.currentYieldsMu.Unlock()
	if known {
		return cached, nil
	}
	var value Yield
	var err error
	if i.runtime != nil && i.runtime.NativeEconomy != nil {
		ctx := context.Background() // Forecast methods retain their existing synchronous API.
		var prepared *NativeEconomicInspector
		prepared, err = i.preparedNativeEconomy(ctx)
		if err == nil {
			var result *NativeCityEconomicResult
			result, err = prepared.City(ctx, city.ID, city.OwnerID, city.Specialists, nil)
			if err == nil {
				if result == nil || !result.ProductionKnown || !result.HappinessKnown {
					err = ErrNativeEconomyUnavailable
				} else {
					value = result.Yield()
				}
			}
		}
	} else {
		value, err = cityYieldForProduction(i.state, *city, i.runtime)
	}
	if err != nil {
		return Yield{}, err
	}
	i.currentYieldsMu.Lock()
	if i.currentYields == nil {
		i.currentYields = map[string]Yield{}
	}
	i.currentYields[cityID] = value
	i.currentYieldsMu.Unlock()
	return value, nil
}
