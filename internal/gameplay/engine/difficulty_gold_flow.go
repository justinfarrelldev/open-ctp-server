package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// CityData::SplitScience/CollectOtherTrade and Player::BeginTurn: split science
// first, then conversion and crime; the AI adjustment changes GROSS income, not
// after-maintenance profit. Building/wage costs and wonder gold happen later.
func retailCityGoldFlow(state *State, city City, runtime *rules.RuntimeRules, sciencePercent int) (gross, net, costs int) {
	for _, building := range city.Buildings {
		if !isObsolete(city.Obsolete, building.ObsoletedBy) {
			costs += building.Upkeep
		}
	}
	if nation := nationForID(state, nationForPlayer(*state, city.OwnerID)); nation != nil && nation.Wages != nil {
		costs += positivePopulation(city.Population) * max(0, 4+*nation.Wages)
	}
	if city.Rioting {
		return 0, 0, costs
	}
	trade := max(0, city.Yields.GrossGoldBeforeCosts)
	science := (trade*sciencePercent + 99) / 100
	gross = max(0, trade-science)
	conversionCity := city
	conversionCity.Yields.Gold = gross
	converted := payConversionGold(state, conversionCity, runtime)
	net = gross - converted
	net -= net * city.Yields.GoldCrimePercent / 100
	return gross, max(0, net), costs
}

func adjustedDifficultyIncome(state State, nation Nation, runtime *rules.RuntimeRules, gross, net int) int {
	if runtime != nil && runtime.DifficultyEffects() != nil && runtime.DifficultyEffects().ControllerPolicy == rules.ControllerNeutralDifficultyV1 {
		return net
	}
	desired := int(float64(gross) * difficultyAIMultiplier(state, nation, runtime, "gold"))
	// The original skips the adjustment if truncation produced zero, and
	// Gold::SubIncome clamps income rather than producing a negative balance.
	if desired <= 0 {
		return net
	}
	return max(0, net+desired-gross)
}
