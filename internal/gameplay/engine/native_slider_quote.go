package engine

import (
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CompileNativeSliderPolicy binds the same source preferences for owner forecasts and ordinary projections.
func CompileNativeSliderPolicy(program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord) (retail.SliderEconomyPolicy, []retail.SliderPreference, error) {
	var p retail.SliderEconomyPolicy
	if program == nil || strategy == nil || strategy.CatalogHash() != program.ContentHash() {
		return p, nil, fmt.Errorf("foreign native slider policy")
	}
	for _, field := range []struct {
		name  string
		value *float64
	}{{"DeficitSpending", &p.DeficitSpending}, {"MaximumWagePercent", &p.MaximumWagePercent}} {
		raw, known := strategy.Scalar(field.name)
		if !known {
			return p, nil, fmt.Errorf("missing source slider %s", field.name)
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return p, nil, fmt.Errorf("invalid source slider %s", field.name)
		}
		*field.value = v
	}
	raw, known := strategy.Scalar("MinimumHappiness")
	if !known {
		return p, nil, fmt.Errorf("missing source minimum happiness")
	}
	h, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return p, nil, err
	}
	p.MinimumHappiness = h
	preferences := []retail.SliderPreference{}
	for _, element := range strategy.Elements("SliderElement") {
		var next retail.SliderPreference
		for _, f := range element.Fields {
			switch f.Key {
			case "Delta":
				if len(f.Values) != 1 || len(f.Fields) != 0 {
					return p, nil, fmt.Errorf("invalid source slider delta")
				}
				v, err := strconv.ParseInt(f.Values[0], 10, 32)
				if err != nil {
					return p, nil, err
				}
				next.Delta = v
			case "Production":
				next.Production = true
			case "Gold":
				next.Gold = true
			case "Food":
				next.Food = true
			}
		}
		if !next.Production && !next.Gold && !next.Food {
			return p, nil, fmt.Errorf("source slider preference has no dimension")
		}
		preferences = append(preferences, next)
	}
	return p, preferences, nil
}

// NativeSliderProbeSocial converts one actual TestSliderSettings probe.
func NativeSliderProbeSocial(expect retail.SliderExpectations, setting retail.SliderSetting) (EconomicSocialSettings, error) {
	actual := func(e, d int64) (int, error) {
		if e < math.MinInt32 || e > math.MaxInt32 || d < math.MinInt32 || d > math.MaxInt32 || e-d < -2 || e-d > 2 {
			return 0, fmt.Errorf("invalid native expectation-relative slider")
		}
		return int(e - d), nil
	}
	work, err := actual(expect.Production, setting.Production)
	if err != nil {
		return EconomicSocialSettings{}, err
	}
	wage, err := actual(expect.Gold, setting.Gold)
	if err != nil {
		return EconomicSocialSettings{}, err
	}
	food, err := actual(expect.Food, setting.Food)
	if err != nil {
		return EconomicSocialSettings{}, err
	}
	return EconomicSocialSettings{Workday: work, Wages: wage, Rations: food}, nil
}

type NativeSliderAssessment struct {
	Known         bool
	Version       string
	KnownTests    retail.SliderTests
	Tests         retail.SliderTests
	NetProduction int64
	Assessment    *retail.SliderEconomicAssessment
}

// AssessNativeSliderQuote is the numeric test on a previously bound own quote.
// It opens no world and grants no permission to apply the candidate settings.
func AssessNativeSliderQuote(actor string, quote *OwnEconomicForecast, policy retail.SliderEconomyPolicy) (NativeSliderAssessment, error) {
	if quote == nil {
		return NativeSliderAssessment{}, nil
	}
	result := NativeSliderAssessment{Version: NativeEconomicForecastVersion, KnownTests: retail.SliderTests{Production: true, Food: true, Happiness: true}, Tests: retail.SliderTests{Food: true, Happiness: true}, NetProduction: int64(quote.FranchiseProduction)}
	facts := retail.EmpireSliderEconomy{PlayerID: actor, Treasury: int64(quote.Treasury), FranchiseProduction: int64(quote.FranchiseProduction), ReadinessCost: int64(quote.ReadinessCost)}
	money := quote.SourceSliderMoney
	byID := map[string]NativeSourceCityMoney{}
	if money != nil {
		if money.Version != NativeSourceSliderMoneyVersion || !money.WholeEmpire || money.Treasury != quote.Treasury || len(money.Cities) != len(quote.Cities) {
			return result, fmt.Errorf("foreign/incomplete source monetary certificate")
		}
		for _, city := range money.Cities {
			if _, dup := byID[city.ID]; dup {
				return result, fmt.Errorf("duplicate monetary city")
			}
			byID[city.ID] = city
		}
	}
	for _, city := range quote.Cities {
		result.NetProduction += int64(city.NetProduction)
		if city.NetFood < 0 {
			result.Tests.Food = false
		}
		happiness := city.NativeMetrics.Happiness
		if happiness == nil {
			result.KnownTests.Happiness = false
		} else if math.IsNaN(*happiness) || math.IsInf(*happiness, 0) {
			return result, fmt.Errorf("invalid native happiness")
		} else if *happiness < float64(policy.MinimumHappiness) {
			result.Tests.Happiness = false
		}
		if money == nil {
			continue
		}
		row, known := byID[city.ID]
		if !known || row.GrossGold != city.GrossGold || row.Wages != city.WagesNeeded || row.Upkeep != city.BuildingUpkeep || row.NetGoldBeforeExplicitCosts != int64(city.NetGold)+int64(row.Wages)+int64(row.Upkeep) {
			return result, fmt.Errorf("substituted native monetary city")
		}
		happy := float64(policy.MinimumHappiness)
		if happiness != nil {
			happy = *happiness
		}
		facts.Cities = append(facts.Cities, retail.SliderCityEconomy{ID: city.ID, OwnerID: actor, NetProduction: int64(city.NetProduction), GrossGold: int64(row.GrossGold), NetGold: row.NetGoldBeforeExplicitCosts, WagesNeeded: int64(row.Wages), NetFood: int64(city.NetFood), Happiness: happy})
		facts.BuildingUpkeep += int64(row.Upkeep)
	}
	result.Tests.Production = result.NetProduction >= int64(quote.ReadinessCost)
	if money == nil {
		return result, nil
	}
	assessment, err := retail.AssessSliderEconomy(facts, policy)
	if err != nil {
		return result, err
	}
	result.KnownTests.Gold = true
	result.Tests.Gold = assessment.Tests.Gold
	result.Known = result.KnownTests.Happiness
	assessment.Tests.Happiness = result.Tests.Happiness
	result.Assessment = &assessment
	return result, nil
}
