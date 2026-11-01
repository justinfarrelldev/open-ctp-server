package rules

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNativeStrategicCityMetricsProfileClosedDeclarationAndLegacyOmission(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `42`, `{"native_strategic_city_metrics_version":null}`, `{"native_strategic_city_metrics_version":"unknown"}`, `{"NATIVE_STRATEGIC_CITY_METRICS_VERSION":"` + NativeStrategicCityMetricsVersion + `"}`, `{"native_strategic_city_metrics_version":"` + NativeStrategicCityMetricsVersion + `","native_strategic_city_metrics_version":"` + NativeStrategicCityMetricsVersion + `"}`} {
		if err := validateNativeStrategicCityMetricsJSON([]byte(raw)); err == nil {
			t.Fatal("malformed source profile admitted", raw)
		}
	}
	for _, rt := range []RuntimeRules{{NativeStrategicCityMetricsVersion: "unknown"}, {NativeStrategicCityMetricsVersion: NativeStrategicCityMetricsVersion}, {NativeStrategicCityMetricsVersion: NativeStrategicCityMetricsVersion, NativeEconomy: &RuntimeNativeEconomy{Version: NativeEconomyVersionV2}}} {
		if err := validateNativeStrategicCityMetrics(rt); err == nil {
			t.Fatal("unbound source profile admitted")
		}
	}
	rt := RuntimeRules{NativeStrategicCityMetricsVersion: NativeStrategicCityMetricsVersion, NativeEconomy: &RuntimeNativeEconomy{Version: NativeEconomyVersionV2, PipelineVersion: NativeEconomicPipelineV1}}
	if err := validateNativeStrategicCityMetrics(rt); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(RuntimeRules{})
	if strings.Contains(string(raw), "native_strategic_city_metrics_version") {
		t.Fatal("absent legacy marker emitted")
	}
}
