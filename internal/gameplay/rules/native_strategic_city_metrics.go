package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeStrategicCityMetricsVersion = "ctp2-source-own-strategic-city-metrics-v1"

func validateNativeStrategicCityMetrics(runtime RuntimeRules) error {
	if runtime.NativeStrategicCityMetricsVersion == "" {
		return nil
	}
	if runtime.NativeStrategicCityMetricsVersion != NativeStrategicCityMetricsVersion || runtime.NativeEconomy == nil || runtime.NativeEconomy.Version != NativeEconomyVersionV2 || runtime.NativeEconomy.PipelineVersion != NativeEconomicPipelineV1 {
		return fmt.Errorf("native strategic metrics require actual source city pipeline")
	}
	return nil
}
func validateNativeStrategicCityMetricsJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("native strategic metrics require runtime object")
	}
	seen, records := false, false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key := token.(string)
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if key == "records" {
			records = true
		}
		if !strings.EqualFold(key, "native_strategic_city_metrics_version") {
			continue
		}
		var version string
		if seen || key != "native_strategic_city_metrics_version" || json.Unmarshal(value, &version) != nil || version != NativeStrategicCityMetricsVersion {
			return fmt.Errorf("unsupported/ambiguous native strategic metrics version")
		}
		seen = true
	}
	if records && seen {
		return fmt.Errorf("native strategic metrics require explicit runtime projection")
	}
	return nil
}
