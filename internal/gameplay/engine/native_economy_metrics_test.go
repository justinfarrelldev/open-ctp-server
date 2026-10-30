package engine

import (
	"context"
	"testing"
)

func TestNativeEconomyUnknownHappinessDoesNotDiscardKnownSourceResources(t *testing.T) {
	state, _ := nativeEconomyState(t)
	// Existing shared centis do not certify exact historical native fractions.
	state.Nations[0].PeaceMovement = &PeaceMovementState{RawHomeDefeat: 1}
	inspector, _ := NewInspector(state)
	quote, err := inspector.OwnNativeEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, CityID: "home"})
	if err != nil || quote == nil {
		t.Fatal("irrelevant missing happiness history discarded known native production", err)
	}
	metrics := quote.Cities[0].NativeMetrics
	if metrics.GrossProduction == nil || *metrics.GrossProduction != 12 || metrics.GrowthRate == nil || *metrics.GrowthRate != 900 || metrics.Happiness != nil || quote.Cities[0].NativePopulation != nil {
		t.Fatalf("native metric-specific unknowns lost: %+v", quote.Cities[0])
	}
}

func TestNativeEconomyCurrentMetricsRequireActualSourceCallbackNotForecast(t *testing.T) {
	state, runtime := nativeEconomyState(t)
	inspector, _ := NewInspector(state)
	if current, err := inspector.OwnNativeCityMetrics(context.Background(), "home", "player-a"); err != nil || current != nil {
		t.Fatal("constructor-only cache falsely certified completed current economic callback", err)
	}
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	inspector, _ = NewInspector(state)
	current, err := inspector.OwnNativeCityMetrics(context.Background(), "home", "player-a")
	if err != nil || current == nil {
		t.Fatal(err)
	}
	// Actual callback used prior crime0: growth900/prod12. Fresh candidate uses
	// the newly stored crime.10 and must not masquerade as these cached getters.
	if *current.GrowthRate != 900 || *current.GrossProduction != 12 || *current.Happiness != 75 || *current.Value != 28 {
		t.Fatalf("current source getters substituted a future probe: %+v", current)
	}
	forecast, err := inspector.OwnNativeEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, CityID: "home"})
	if err != nil || forecast == nil {
		t.Fatal(err)
	}
	if *forecast.Cities[0].NativeMetrics.GrowthRate != 750 {
		t.Fatalf("fresh source growth with retained crime differs literally: %+v", forecast.Cities[0])
	}
	if foreign, err := inspector.OwnNativeCityMetrics(context.Background(), "home", "player-b"); err != nil || foreign != nil {
		t.Fatal("foreign native city getters disclosed", err)
	}
}
