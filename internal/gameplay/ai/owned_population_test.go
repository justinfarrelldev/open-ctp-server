package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedPopulationIgnoresIrrelevantUnknownOtherCity(t *testing.T) {
	_, input, source := economicInputFixture(t)
	input.Projection.Cities = append(input.Projection.Cities, visibility.CityProjection{ID: "other-unknown", OwnerID: "own", Stale: true})
	bounds := &OwnedPopulationBounds{MaximumWorkers: 3, Available: [5]bool{true, true, true, true, true}}
	rule := retail.SpecialistRule{Fraction: .5, Percent: [5]float64{0, 1, 1, 1, 1}}
	result, err := PlanOwnedPopulation(context.Background(), input, source, "city", bounds, rule)
	if err != nil || !result.Known || result.Command == nil {
		t.Fatal("one-city known benefit required irrelevant unknown city", err)
	}
	empire, err := AssessOwnedSliderEconomy(context.Background(), input, source, retail.SliderSetting{}, retail.SliderExpectations{}, retail.SliderEconomyPolicy{})
	if err != nil || empire.Known {
		t.Fatal("incomplete empire economics certified", err)
	}
}

func TestOwnedPopulationCurrentCountsCannotBeSubstituted(t *testing.T) {
	_, input, source := economicInputFixture(t)
	source.change = func(q *engine.OwnEconomicForecast) { q.Cities[0].Specialists = map[string]int{} }
	bounds := &OwnedPopulationBounds{MaximumWorkers: 3, Available: [5]bool{true, true, true, true, true}}
	if _, err := PlanOwnedPopulation(context.Background(), input, source, "city", bounds, retail.SpecialistRule{}); err == nil {
		t.Fatal("source current counts contradicted current owner DTO without rejection")
	}
}

func TestOwnedPopulationMissingBoundsActionAndMalformedBodyStayUnavailable(t *testing.T) {
	_, input, source := economicInputFixture(t)
	bounds := &OwnedPopulationBounds{MaximumWorkers: 3, Available: [5]bool{true, true, true, true, true}}
	rule := retail.SpecialistRule{Fraction: .5, Percent: [5]float64{0, 1, 1, 1, 1}}
	missing, err := PlanOwnedPopulation(context.Background(), input, source, "city", nil, rule)
	if err != nil || missing.Known || source.calls != 0 {
		t.Fatal("unknown native bounds guessed", err)
	}
	for index := range input.Projection.LegalActions {
		if input.Projection.LegalActions[index].Command == engine.CommandSetSpecialists {
			input.Projection.LegalActions[index].Payload = []byte(`{"city_id":"city","specialists":{"POP_SLAVE":1},"effects":[]}`)
		}
	}
	if _, err := PlanOwnedPopulation(context.Background(), input, source, "city", bounds, rule); err == nil {
		t.Fatal("extra authority propagated from action template")
	}
	input.Projection.LegalActions = nil
	missing, err = PlanOwnedPopulation(context.Background(), input, source, "city", bounds, rule)
	if err != nil || missing.Known || missing.Command != nil {
		t.Fatal("unadvertised population command fabricated", err)
	}
}

func TestOwnedPopulationForecastProbeMissingMidwayCannotPublishPartialPlan(t *testing.T) {
	_, input, source := economicInputFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	source.change = func(q *engine.OwnEconomicForecast) {
		if source.calls == 2 {
			cancel()
		}
	}
	plan, err := PlanOwnedPopulation(ctx, input, source, "city", &OwnedPopulationBounds{MaximumWorkers: 3, Available: [5]bool{true, true, true, true, true}}, retail.SpecialistRule{Fraction: .5, Percent: [5]float64{0, 1, 1, 1, 1}})
	if err == nil || plan.Known || plan.Command != nil {
		t.Fatal("cancelled source callback published partial assignment")
	}
}
