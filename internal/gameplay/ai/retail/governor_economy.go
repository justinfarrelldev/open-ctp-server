package retail

import (
	"fmt"
	"strings"
)

// SliderCityEconomy is a fresh own-city candidate forecast, never cached live
// processed counters. NetGold is spendable commerce after modifiers/conversion/
// crime but BEFORE the wages/building costs assessed here (no double charging).
type SliderCityEconomy struct {
	ID, OwnerID                                             string
	NetProduction, GrossGold, NetGold, WagesNeeded, NetFood int64
	Happiness                                               float64
}
type EmpireSliderEconomy struct {
	PlayerID                                                     string
	Cities                                                       []SliderCityEconomy
	FranchiseProduction, ReadinessCost, Treasury, BuildingUpkeep int64
}
type SliderEconomyPolicy struct {
	MinimumHappiness                    int64
	MaximumWagePercent, DeficitSpending float64
}
type SliderEconomicAssessment struct {
	Tests                                                                         SliderTests
	NetProduction, Wages, GrossGold, NetGold, GoldCosts, GoldDelta, ProjectedGold int64
}

// Beyond this range binary64 cannot exactly represent every integer. Original
// values were sint32; checked wider totals avoid their overflow without silently
// rounding large counts during the retained double policy comparisons.
const maxSliderEconomicInteger int64 = 1 << 53

func exactSliderInteger(value int64) bool {
	return value >= -maxSliderEconomicInteger && value <= maxSliderEconomicInteger
}

// AssessSliderEconomy implements TestSliderSettings's resource gates with the
// explicitly documented AI-015 deficit/insolvency/zero-income corrections. It
// consumes supplied forecasts only; producing complete fresh city economics is
// a separate contract, not permission to read a hidden canonical world.
func AssessSliderEconomy(facts EmpireSliderEconomy, policy SliderEconomyPolicy) (SliderEconomicAssessment, error) {
	if strings.TrimSpace(facts.PlayerID) == "" || !finite(policy.MaximumWagePercent) || policy.MaximumWagePercent < 0 || policy.MaximumWagePercent > 1 || !finite(policy.DeficitSpending) || policy.DeficitSpending < 0 || policy.DeficitSpending > 1 || !exactSliderInteger(policy.MinimumHappiness) {
		return SliderEconomicAssessment{}, fmt.Errorf("invalid slider economic identity/policy")
	}
	for _, value := range []int64{facts.FranchiseProduction, facts.ReadinessCost, facts.Treasury, facts.BuildingUpkeep} {
		if value < 0 || !exactSliderInteger(value) {
			return SliderEconomicAssessment{}, fmt.Errorf("invalid slider empire resources")
		}
	}
	result := SliderEconomicAssessment{Tests: SliderTests{true, true, true, true}}
	seen := make(map[string]bool, len(facts.Cities))
	add := func(total *int64, value int64) error {
		if !exactSliderInteger(value) {
			return fmt.Errorf("slider economic input exceeds exact integer range")
		}
		next, err := checkedGovernorAdd(*total, value)
		if err != nil {
			return err
		}
		if !exactSliderInteger(next) {
			return fmt.Errorf("slider economic total exceeds exact integer range")
		}
		*total = next
		return nil
	}
	for _, city := range facts.Cities {
		if strings.TrimSpace(city.ID) == "" || seen[city.ID] || city.OwnerID != facts.PlayerID || !finite(city.Happiness) || city.WagesNeeded < 0 || city.GrossGold < 0 || !exactSliderInteger(city.NetFood) {
			return SliderEconomicAssessment{}, fmt.Errorf("invalid/foreign slider city forecast")
		}
		seen[city.ID] = true
		if city.Happiness < float64(policy.MinimumHappiness) {
			result.Tests.Happiness = false
		}
		if city.NetFood < 0 {
			result.Tests.Food = false
		}
		for _, sum := range []struct {
			target *int64
			value  int64
		}{{&result.NetProduction, city.NetProduction}, {&result.Wages, city.WagesNeeded}, {&result.GrossGold, city.GrossGold}, {&result.NetGold, city.NetGold}} {
			if err := add(sum.target, sum.value); err != nil {
				return SliderEconomicAssessment{}, err
			}
		}
	}
	if err := add(&result.NetProduction, facts.FranchiseProduction); err != nil {
		return SliderEconomicAssessment{}, err
	}
	result.Tests.Production = result.NetProduction >= facts.ReadinessCost
	if result.GrossGold == 0 {
		result.Tests.Gold = result.Wages == 0
	} else if float64(result.Wages)/float64(result.GrossGold) > policy.MaximumWagePercent {
		result.Tests.Gold = false
	}
	result.GoldCosts = result.Wages
	if err := add(&result.GoldCosts, facts.BuildingUpkeep); err != nil {
		return SliderEconomicAssessment{}, err
	}
	var err error
	result.GoldDelta, err = checkedGovernorSubtract(result.NetGold, result.GoldCosts)
	if err != nil {
		return SliderEconomicAssessment{}, err
	}
	result.ProjectedGold, err = checkedGovernorAdd(facts.Treasury, result.GoldDelta)
	if err != nil {
		return SliderEconomicAssessment{}, err
	}
	if result.ProjectedGold < 0 {
		result.Tests.Gold = false
	}
	if result.GoldDelta < 0 {
		// GoldDelta can span twice the bounded input range; the exact delta must not
		// be rounded into an apparent acceptable budget. Reject that exceptional
		// range before negation/float conversion, not after a lossy comparison.
		if !exactSliderInteger(result.GoldDelta) {
			return SliderEconomicAssessment{}, fmt.Errorf("slider deficit exceeds exact integer range")
		}
		limit := float64(facts.Treasury) * policy.DeficitSpending
		if float64(-result.GoldDelta) > limit {
			result.Tests.Gold = false
		}
	}
	// No aggregate or city field is mutated and no policy search is run here.
	return result, nil
}
