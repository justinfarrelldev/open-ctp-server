package ai

import (
	"context"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestOwnedSharedSliderCashIsUnknownNotPretaxProjectedTreasury(t *testing.T) {
	_, input, source := economicInputFixture(t)
	result, err := AssessOwnedSliderEconomy(context.Background(), input, source, retail.SliderSetting{}, retail.SliderExpectations{}, retail.SliderEconomyPolicy{MinimumHappiness: 75, MaximumWagePercent: 1})
	if err != nil || result.Known {
		t.Fatal("source pretax probes falsely certified complete TestSliderSettings/cash", result, err)
	}
	evaluator, err := OwnedSliderEvaluator(context.Background(), input, source, retail.SliderExpectations{}, retail.SliderEconomyPolicy{MinimumHappiness: 75, MaximumWagePercent: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := evaluator(context.Background(), retail.SliderSetting{}); !errors.Is(err, ErrEconomicForecastUnavailable) {
		t.Fatal("unknown cash became passed or failed gold test", err)
	}
	// Independent own source specialist metric probes remain executable.
	resultPop, err := PlanOwnedPopulation(context.Background(), input, source, "city", &OwnedPopulationBounds{MaximumWorkers: 3, Available: [5]bool{true, true, true, true, true}}, retail.SpecialistRule{Fraction: .5, Percent: [5]float64{0, 1, 1, 1, 1}})
	if err != nil || !resultPop.Known || resultPop.Command == nil {
		t.Fatal("unknown unrelated cash disabled known specialist benefits", err)
	}
}
