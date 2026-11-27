package ai

import (
	"context"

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
	social, err := engine.NativeSliderProbeSocial(expect, setting)
	if err != nil {
		return OwnedSliderAssessment{}, err
	}
	quote, err := reader.query(ctx, "", nil, &social)
	if err != nil || quote == nil {
		return OwnedSliderAssessment{}, err
	}
	result, err := engine.AssessNativeSliderQuote(reader.identity.PlayerID, quote, policy)
	return OwnedSliderAssessment(result), err
}
