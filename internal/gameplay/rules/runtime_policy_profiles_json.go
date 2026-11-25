package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Legacy pins may omit selectors, but an explicit selection must not be
// shadowed by a duplicate field or discarded by record compilation.
func validateRuntimePolicyProfilesJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("city-center yields require rules object")
	}
	records, selected, alias, productionSelected, queueSelected := false, false, false, false, false
	nativeDifficultySelected, recordsAlias, startingAdvancesAmbiguous := false, false, false
	var startingAdvances json.RawMessage
	count := 0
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
		records = records || key == "records"
		recordsAlias = recordsAlias || strings.EqualFold(key, "records")
		if strings.EqualFold(key, "starting_advances") {
			startingAdvancesAmbiguous = startingAdvancesAmbiguous || key != "starting_advances" || startingAdvances != nil
			startingAdvances = value
		}
		if strings.EqualFold(key, "native_difficulty_policy") {
			var profile RuntimeNativeDifficultyPolicy
			if nativeDifficultySelected || key != "native_difficulty_policy" || json.Unmarshal(value, &profile) != nil {
				return fmt.Errorf("ambiguous/unsupported native difficulty policy selection")
			}
			nativeDifficultySelected = true
		}
		if strings.EqualFold(key, "production_timing_version") {
			var version string
			if productionSelected || key != "production_timing_version" || json.Unmarshal(value, &version) != nil || version != OwnerProductionCadenceVersion {
				return fmt.Errorf("ambiguous/unsupported production timing selection")
			}
			productionSelected = true
		}
		if strings.EqualFold(key, "production_queue_policy") {
			var policy *RuntimeProductionQueuePolicy
			if queueSelected || key != "production_queue_policy" || json.Unmarshal(value, &policy) != nil || policy == nil {
				return fmt.Errorf("ambiguous/unsupported production queue selection")
			}
			queueSelected = true
		}
		if strings.EqualFold(key, "movement") {
			count++
			alias = alias || key != "movement"
			found, err := validateCityYieldPolicySelectionJSON(value)
			if err != nil {
				return err
			}
			selected = selected || found
		}
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if nativeDifficultySelected {
		if recordsAlias || startingAdvancesAmbiguous {
			return fmt.Errorf("native difficulty policy selection requires unambiguous runtime definitions")
		}
		if err := validateNativeDifficultyStartingAdvancesJSON(startingAdvances); err != nil {
			return err
		}
	}
	if (productionSelected || queueSelected) && records {
		return fmt.Errorf("production policy selection requires runtime definitions")
	}
	if selected && (records || count != 1 || alias) {
		return fmt.Errorf("ambiguous city-center yield root or discarded record selection")
	}
	return nil
}
func validateCityYieldPolicySelectionJSON(raw []byte) (bool, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return false, nil
	} // legacy shape errors keep their ordinary decoder path
	seen := false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return false, err
		}
		key := token.(string)
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return false, err
		}
		if strings.EqualFold(key, "city_center_yield_version") {
			var version string
			if seen || key != "city_center_yield_version" || json.Unmarshal(value, &version) != nil || version != AdditiveCityCenterYieldVersion {
				return false, fmt.Errorf("ambiguous/unsupported city-center yield selection")
			}
			seen = true
		}
	}
	return seen, nil
}
