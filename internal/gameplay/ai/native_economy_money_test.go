package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

type nativeMoneyBoundarySource struct{ input ControllerInput }

func (s nativeMoneyBoundarySource) EconomicForecast(ctx context.Context, identity ControllerIdentity, r engine.OwnEconomicForecastRequest) (*engine.OwnEconomicForecast, error) {
	happy := 75.25
	quote := &engine.OwnEconomicForecast{Request: r, Treasury: 100, Social: *r.Social, SourceSliderMoney: &engine.NativeSourceSliderMoney{Version: engine.NativeSourceSliderMoneyVersion, WholeEmpire: true, Treasury: 100}}
	for _, city := range s.input.Projection.Cities {
		if city.OwnerID != identity.PlayerID {
			continue
		}
		quote.Cities = append(quote.Cities, engine.OwnEconomicCityForecast{ID: city.ID, Population: city.Population, Specialists: city.Specialists, ProducedFood: 60, NetFood: 36, GrossProduction: 12, NetProduction: 12, GrossGold: 40, NetGold: 16, WagesNeeded: 8, NativeMetrics: engine.NativeCityEconomicMetrics{Happiness: &happy}})
		quote.SourceSliderMoney.Cities = append(quote.SourceSliderMoney.Cities, engine.NativeSourceCityMoney{ID: city.ID, GrossGold: 40, NetGoldBeforeExplicitCosts: 24, Wages: 8})
	}
	return quote, nil
}

// DTO admission fixture, NOT a source-parity/ordinary-execution oracle; engine
// literal tests independently produce these actual source-scope money facts.
func TestOwnedNativeSliderMoneyUsesScopedCertificateAndDoesNotDoubleCharge(t *testing.T) {
	_, input, _ := economicInputFixture(t)
	assessment, err := AssessOwnedNativeSliderEconomy(context.Background(), input, nativeMoneyBoundarySource{input}, retail.SliderSetting{}, retail.SliderExpectations{}, retail.SliderEconomyPolicy{MinimumHappiness: 75, MaximumWagePercent: 1, DeficitSpending: 0})
	if err != nil || !assessment.Known || assessment.Assessment == nil || assessment.Assessment.GoldDelta != 16 || assessment.Assessment.ProjectedGold != 116 {
		t.Fatalf("source-only budget certificate/twice-cost guard: %+v %v", assessment, err)
	}
}
