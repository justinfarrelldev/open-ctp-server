package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeStrategicMetricsFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	state, rt := nativePipelineState(t)
	rt.NativeStrategicCityMetricsVersion = rules.NativeStrategicCityMetricsVersion
	repinNativePipeline(t, &state, rt)
	state.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 44, RulesHash: state.Rules.ContentHash, CatalogHash: strings.Repeat("a", 64)}
	return state, rt
}

// CityData.cpp5118 GetValue is not net Yield; citydata.h334/430/857 are
// retained getters, and CityData4399 returns double happiness. Source BIO
// production admission is unavailable here: no marker can certify old zero-BIO.
func TestNativeStrategicCityMetricsRetainActualCallbackAndIndependentUnknowns(t *testing.T) {
	ctx := context.Background()
	state, rt := nativeStrategicMetricsFixture(t)
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	birth, err := inspector.OwnNativeStrategicCityMetrics(ctx, "player-a")
	if err != nil || birth == nil || len(birth.Cities) != 1 || birth.Cities[0].CacheTurn != nil || birth.Cities[0].Metrics.GrossGold != nil {
		t.Fatal("birth snapshot became evaluated resource history", birth, err)
	}
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], rt); err != nil {
		t.Fatal(err)
	}
	actualTurn := state.Cities[0].NativeEconomy.Turn
	actualGold := state.Cities[0].NativeEconomy.GrossGold
	actualGrowth := state.Cities[0].NativeEconomy.GrowthRate
	actualHappy := state.Cities[0].NativeEconomy.Happiness
	// A later source turn before the next city callback retains these getters.
	state.Phase.Turn++
	state.Cities[0].Yields = Yield{Gold: 99999, Production: 99999}
	state.Nations[0].GovernmentID = "GOVERNMENT_ANARCHY"
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := inspector.OwnNativeStrategicCityMetrics(ctx, "player-a")
	if err != nil || quote == nil {
		t.Fatal(err)
	}
	city := quote.Cities[0]
	if city.CacheTurn == nil || *city.CacheTurn != actualTurn || city.Metrics.GrossGold == nil || *city.Metrics.GrossGold != float64(actualGold) || *city.Metrics.GrowthRate != float64(actualGrowth) || *city.Metrics.Happiness != actualHappy || city.Metrics.GrossProduction != nil || city.Metrics.Value != nil {
		t.Fatal("source cache replaced by future forecast/net yield/absent BIO", city)
	}
	raw, _ := json.Marshal(quote)
	var restored NativeStrategicCityMetricsObservation
	if err := json.Unmarshal(raw, &restored); err != nil || !reflect.DeepEqual(restored, *quote) {
		t.Fatal("strict DTO restart", err)
	}
	*city.Metrics.Happiness = 999
	again, err := inspector.OwnNativeStrategicCityMetrics(ctx, "player-a")
	if err != nil || *again.Cities[0].Metrics.Happiness != actualHappy || state.Cities[0].NativeEconomy.Happiness != actualHappy {
		t.Fatal("owner DTO aliases source cache", err)
	}
	old, _ := CanonicalStateJSON(state)
	_, err = inspector.OwnNativeStrategicCityMetrics(ctx, "player-b")
	if err != nil {
		t.Fatal(err)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(old, after) {
		t.Fatal("metrics query mutates source state")
	}
}
func TestNativeStrategicCityMetricsEmptyKnownUnknownRosterLegacyAndCancellation(t *testing.T) {
	ctx := context.Background()
	state, rt := nativeStrategicMetricsFixture(t)
	inspector, _ := NewInspector(state)
	empty, err := inspector.OwnNativeStrategicCityMetrics(ctx, "player-b")
	if err != nil || empty == nil || empty.Cities == nil || len(empty.Cities) != 0 {
		t.Fatal("genuine empty source cohort became unknown", empty, err)
	}
	state.Nations[0].NativeEconomy.CityOrder = nil
	inspector, _ = NewInspector(state)
	if _, err := inspector.OwnNativeStrategicCityMetrics(ctx, "player-a"); err == nil {
		t.Fatal("missing source array sorted into complete census")
	}
	state, rt = nativeStrategicMetricsFixture(t)
	rt.NativeStrategicCityMetricsVersion = ""
	repinNativePipeline(t, &state, rt)
	state.AIControl.RulesHash = state.Rules.ContentHash
	inspector, _ = NewInspector(state)
	if old, err := inspector.OwnNativeStrategicCityMetrics(ctx, "player-a"); err != nil || old != nil {
		t.Fatal("old profile acquired observer capability", old, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := inspector.OwnNativeStrategicCityMetrics(ctx, "player-a"); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err := inspector.OwnNativeStrategicCityMetrics(nil, "player-a"); err == nil {
		t.Fatal("nil context admitted")
	}
}

func TestNativeStrategicCityMetricsClosedNullableScalarsAndExactBounds(t *testing.T) {
	state, rt := nativeStrategicMetricsFixture(t)
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], rt); err != nil {
		t.Fatal(err)
	}
	inspector, _ := NewInspector(state)
	quote, err := inspector.OwnNativeStrategicCityMetrics(context.Background(), "player-a")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(quote)
	for _, bad := range []string{
		`null`, `[]`, string(raw) + ` {}`,
		strings.Replace(string(raw), `"cities":[`, `"cities":null,"ignored":[`, 1),
		strings.Replace(string(raw), `"growth_rate":`, `"Growth_Rate":`, 1),
		strings.Replace(string(raw), `"happiness":`, `"happiness":0,"happiness":`, 1),
		strings.Replace(string(raw), `"metrics":{`, `"metrics":{"foreign":1,`, 1),
		strings.Replace(string(raw), `"cache_turn":1`, `"cache_turn":null`, 1),
	} {
		var decoded NativeStrategicCityMetricsObservation
		if err := json.Unmarshal([]byte(bad), &decoded); err == nil {
			t.Fatal("malformed/null/alias metric shape admitted", bad)
		}
	}
	quote.Cities[0].Metrics.Happiness = new(float64)
	quote.Cities[0].Metrics.GrowthRate = new(float64)
	quote.Cities[0].Metrics.GrossGold = new(float64)
	raw, _ = json.Marshal(quote)
	var decoded NativeStrategicCityMetricsObservation
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Cities[0].Metrics.Happiness == nil || *decoded.Cities[0].Metrics.Happiness != 0 {
		t.Fatal("known zero confused with unknown", err)
	}
	quote.Cities[0].ID = strings.Repeat("x", 4097)
	if err := ValidateNativeStrategicCityMetrics(*quote); err == nil {
		t.Fatal("unbounded city ref")
	}
}

func TestNativeStrategicCityMetricsActualCallbackJSONBRetainedRestart(t *testing.T) {
	db := nativeSourceTEMPDatabase(t)
	state, rt := nativeStrategicMetricsFixture(t)
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], rt); err != nil {
		t.Fatal(err)
	}
	inspector, _ := NewInspector(state)
	expected, err := inspector.OwnNativeStrategicCityMetrics(context.Background(), "player-a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TEMP TABLE native_strategic_metrics_state(state JSONB)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO native_strategic_metrics_state VALUES($1::jsonb)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := db.Get(&stored, `SELECT state::text FROM native_strategic_metrics_state`); err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	inspector, err = NewInspector(loaded)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := inspector.OwnNativeStrategicCityMetrics(context.Background(), "player-a")
	if err != nil || !reflect.DeepEqual(expected, actual) {
		t.Fatal("actual JSONB retained source metric changed", actual, err)
	}
}
