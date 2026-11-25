package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeTerrainWorkVersion = "ctp2-source-terrain-work-v1"

func validateNativeTerrainWork(runtime RuntimeRules) error {
	if runtime.NativeTerrainWorkVersion == "" {
		return nil
	}
	if runtime.NativeTerrainWorkVersion != NativeTerrainWorkVersion || runtime.NativeSourceEventsVersion != NativeSourceEventsVersion || runtime.NativeController == nil || runtime.NativeController.Version != NativeParticipantLifecycleVersion || runtime.NativeEconomy == nil || runtime.NativeEconomy.Version != NativeEconomyVersionV2 || runtime.NativeEconomy.PipelineVersion != NativeEconomicPipelineV1 {
		return fmt.Errorf("native terrain work requires source participant and economic pipeline")
	}
	return nil
}

func validateNativeTerrainWorkJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return fmt.Errorf("native terrain work profile requires object")
	}
	seen := false
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return err
		}
		key := token.(string)
		if !strings.EqualFold(key, "native_terrain_work_version") {
			continue
		}
		var version string
		if seen || key != "native_terrain_work_version" || json.Unmarshal(value, &version) != nil || version != NativeTerrainWorkVersion {
			return fmt.Errorf("ambiguous/unsupported native terrain work profile")
		}
		seen = true
	}
	return nil
}
