package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// AssessOwnedNativeSliderEconomy consumes only the authenticated source OWN
// TestSlider monetary certificate, not a prediction of actual end-year gold.
// Missing happiness does not hide independently certified money/resource tests.
func AssessOwnedNativeSliderEconomy(ctx context.Context, input ControllerInput, source EconomicForecastSource, setting retail.SliderSetting, expect retail.SliderExpectations, policy retail.SliderEconomyPolicy) (OwnedSliderAssessment, error) {
	reader, err := prepareOwnedEconomicReader(ctx, input, source)
	if err != nil || reader == nil {
		return OwnedSliderAssessment{}, err
	}
	reader.version = engine.NativeEconomicForecastVersion
	actual := func(e, d int64) (int, error) {
		if e < math.MinInt32 || e > math.MaxInt32 || d < math.MinInt32 || d > math.MaxInt32 || e-d < -2 || e-d > 2 {
			return 0, fmt.Errorf("invalid native expectation-relative slider")
		}
		return int(e - d), nil
	}
	work, err := actual(expect.Production, setting.Production)
	if err != nil {
		return OwnedSliderAssessment{}, err
	}
	wage, err := actual(expect.Gold, setting.Gold)
	if err != nil {
		return OwnedSliderAssessment{}, err
	}
	food, err := actual(expect.Food, setting.Food)
	if err != nil {
		return OwnedSliderAssessment{}, err
	}
	quote, err := reader.query(ctx, "", nil, &engine.EconomicSocialSettings{Workday: work, Wages: wage, Rations: food})
	if err != nil || quote == nil {
		return OwnedSliderAssessment{}, err
	}
	result := OwnedSliderAssessment{Version: engine.NativeEconomicForecastVersion, KnownTests: retail.SliderTests{Production: true, Food: true, Happiness: true}, Tests: retail.SliderTests{Food: true, Happiness: true}, NetProduction: int64(quote.FranchiseProduction)}
	facts := retail.EmpireSliderEconomy{PlayerID: reader.identity.PlayerID, Treasury: int64(quote.Treasury), FranchiseProduction: int64(quote.FranchiseProduction), ReadinessCost: int64(quote.ReadinessCost)}
	money := quote.SourceSliderMoney
	byID := map[string]engine.NativeSourceCityMoney{}
	if money != nil {
		if money.Version != engine.NativeSourceSliderMoneyVersion || !money.WholeEmpire || money.Treasury != quote.Treasury || len(money.Cities) != len(quote.Cities) {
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
		facts.Cities = append(facts.Cities, retail.SliderCityEconomy{ID: city.ID, OwnerID: reader.identity.PlayerID, NetProduction: int64(city.NetProduction), GrossGold: int64(row.GrossGold), NetGold: row.NetGoldBeforeExplicitCosts, WagesNeeded: int64(row.Wages), NetFood: int64(city.NetFood), Happiness: happy})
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
