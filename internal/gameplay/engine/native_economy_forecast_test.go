package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"testing"
)

func TestNativeEconomyOwnerMetricForecastIsSourceBackedReadonlyAndFresh(t *testing.T) {
	state, _ := nativeEconomyState(t)
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	request := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, CityID: "home"}
	before, _ := CanonicalStateJSON(state)
	quote, err := inspector.OwnNativeEconomicForecast(context.Background(), request)
	if err != nil || quote == nil {
		t.Fatal(err)
	}
	viaSource, err := inspector.OwnEconomicForecast(context.Background(), request)
	if err != nil || viaSource == nil || viaSource.Cities[0].NativeMetrics.GrossProduction == nil || *viaSource.Cities[0].NativeMetrics.GrossProduction != 12 {
		t.Fatal("native profile did not dispatch through existing owner source API", err)
	}
	metrics := quote.Cities[0].NativeMetrics
	if metrics.Value == nil || *metrics.Value != 28 || metrics.GrossProduction == nil || *metrics.GrossProduction != 12 || metrics.GrossGold == nil || *metrics.GrossGold != 40 || metrics.GrowthRate == nil || *metrics.GrowthRate != 900 || metrics.Happiness == nil || *metrics.Happiness != 75 {
		t.Fatalf("literal own native source metrics: %+v", metrics)
	}
	if quote.CashAvailable {
		t.Fatal("native city income became complete empire cash certification")
	}
	bounds := quote.Cities[0].NativePopulation
	if bounds == nil || !bounds.FoodWorkersFeasible || bounds.MinimumWorkers != 0 || bounds.MaximumWorkers != 3 || bounds.EntertainerMinimum != 0 || bounds.EntertainerMaximum != 5 || bounds.Available != ([5]bool{false, true, true, true, true}) {
		t.Fatalf("source-native bound/ordinal producer: %+v", bounds)
	}
	request.Specialists = map[string]int{"POP_SLAVE": 1, "POP_FARMER": 1}
	farmer, err := inspector.OwnNativeEconomicForecast(context.Background(), request)
	if err != nil || farmer == nil {
		t.Fatal(err)
	}
	// AI-065 indices use total terrain workers; partial ratio=(1 worker+1 slave)/6.
	// Native farmer30 adds AFTER terrain50, so produced food80 (not fixed server3).
	if farmer.Cities[0].ProducedFood != 80 || *farmer.Cities[0].NativeMetrics.GrossProduction != 10 {
		t.Fatalf("absolute source specialist probe: %+v", farmer.Cities[0])
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("native readonly probe changed canonical cache/population/food/RNG")
	}
	*metrics.Happiness = 999
	again, _ := inspector.OwnNativeEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, CityID: "home"})
	if *again.Cities[0].NativeMetrics.Happiness != 75 {
		t.Fatal("native metric pointer aliases canonical/source cache")
	}
	for _, mutate := range []func(*OwnEconomicForecastRequest){func(r *OwnEconomicForecastRequest) { r.Revision++ }, func(r *OwnEconomicForecastRequest) { r.CityID = "foreign" }, func(r *OwnEconomicForecastRequest) { r.RulesHash = "foreign" }, func(r *OwnEconomicForecastRequest) {
		r.Specialists = map[string]int{"POP_SLAVE": 1, "POP_FARMER": math.MaxInt}
	}} {
		bad := request
		mutate(&bad)
		if quote, err := inspector.OwnNativeEconomicForecast(context.Background(), bad); err == nil || quote != nil {
			t.Fatal("foreign/stale/malformed native metric quote", err)
		}
	}
}

func TestNativeEconomyMissingHistoryNeverReconstructsLegacyIntegerCaches(t *testing.T) {
	state, _ := nativeEconomyState(t)
	state.Cities[0].NativeEconomy = nil
	state.Cities[0].Happiness = 999
	state.Cities[0].CrimePercent = 50
	inspector, _ := NewInspector(state)
	request := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash}
	if quote, err := inspector.OwnNativeEconomicForecast(context.Background(), request); err != nil || quote != nil {
		t.Fatal("legacy source history fabricated", err)
	}
}

func TestNativeEconomyFractionalCacheClosedPersistenceAndOwnedClone(t *testing.T) {
	state, _ := nativeEconomyState(t)
	state.Cities[0].NativeEconomy.Happiness = 77.75
	state.Cities[0].NativeEconomy.Crime = .06525
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Cities[0].NativeEconomy.Happiness != 77.75 || restored.Cities[0].NativeEconomy.Crime != .06525 {
		t.Fatal("native fractions narrowed across restart")
	}
	clone, err := cloneOwnedState(state)
	if err != nil {
		t.Fatal(err)
	}
	clone.Cities[0].NativeEconomy.Happiness = 0
	if state.Cities[0].NativeEconomy.Happiness != 77.75 {
		t.Fatal("execution clone aliases native source cache")
	}
	cache, _ := json.Marshal(state.Cities[0].NativeEconomy)
	for _, bad := range [][]byte{bytes.Replace(cache, []byte(`"crime":0.06525`), []byte(`"crime":null`), 1), bytes.Replace(cache, []byte(`"crime":0.06525`), []byte(`"crime":0,"crime":0`), 1)} {
		var next NativeCityEconomyState
		if json.Unmarshal(bad, &next) == nil {
			t.Fatal("missing/null/duplicate native state facts admitted")
		}
	}
}
