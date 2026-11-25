package engine

import "math"

const ProductionCandidateForecastVersion = "ctp2-production-candidate-forecasts-v1"

// ProductionCandidateForecasts inherits its city, revision, rules hash and
// operation from ProductionOptions. Each estimate starts at full cost.
type ProductionCandidateForecasts struct {
	Version    string                        `json:"version"`
	PlayerID   string                        `json:"player_id"`
	Turn       int                           `json:"turn"`
	Status     string                        `json:"status"`
	Rate       *int                          `json:"rate,omitempty"`
	Assumption string                        `json:"assumption"`
	Estimates  []ProductionCandidateEstimate `json:"estimates"`
}

type ProductionCandidateEstimate struct {
	ItemID       string `json:"item_id"`
	AdjustedCost *int   `json:"adjusted_cost,omitempty"`
	Status       string `json:"status"`
	Turns        *int   `json:"turns,omitempty"`
}

func (i *Inspector) productionCandidateForecasts(city City, actor string, items []ProductionItem) *ProductionCandidateForecasts {
	nation := nationForID(&i.state, nationForPlayer(i.state, actor))
	out := &ProductionCandidateForecasts{
		Version: ProductionCandidateForecastVersion, PlayerID: actor, Turn: i.state.Phase.Turn,
		Status: "unavailable", Assumption: "full-cost-at-current-effective-rate",
		Estimates: make([]ProductionCandidateEstimate, len(items)),
	}
	rate, rateKnown := i.effectiveProductionRate(city, actor, nation)
	if rateKnown {
		out.Rate = &rate
		out.Status = "available"
		if rate <= 0 {
			out.Status = "stalled"
		}
	}
	// One private allocation holds the optional numbers without aliasing fields,
	// other rows or later observations.
	values := make([][2]int, len(items))
	for n, item := range items {
		row := &out.Estimates[n]
		row.ItemID = item.ID
		row.Status = "unavailable"
		if item.Kind == ProductionCapitalization || item.Kind == ProductionInfrastructure {
			row.Status = "continuous"
			continue
		}
		cost, known := observableProductionCost(i.state, actor, item, i.runtime)
		if !known {
			continue
		}
		values[n][0] = cost
		row.AdjustedCost = &values[n][0]
		if !rateKnown {
			continue
		}
		if rate <= 0 {
			row.Status = "stalled"
			continue
		}
		row.Status = "estimated"
		values[n][1] = turnsAtRate(cost, rate)
		row.Turns = &values[n][1]
	}
	return out
}

func (i *Inspector) effectiveProductionRate(city City, actor string, nation *Nation) (int, bool) {
	if hasEffect(city.Effects, EffectInjunction) {
		return 0, true
	}
	if nation == nil {
		return 0, false
	}
	yield, err := i.currentCityYield(city.ID, actor)
	if err != nil {
		return 0, false
	}
	percent := publicWorksPercentForNation(*nation)
	if percent > 0 && yield.Production > math.MaxInt/percent {
		// The current execution allocator cannot represent this product.
		return 0, false
	}
	rate, _ := allocateProduction(yield.Production, percent)
	return rate, true
}
