package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func validateNativeUnitMovementProfileJSON(raw []byte) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("null native movement trait")
	}
	var profile RuntimeNativeUnitMovement
	return json.Unmarshal(raw, &profile)
}
func validateNativeUnitMovementJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	unitArrays := 0
	noncanonicalUnits := false
	selector := false
	found := false
	records := false
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if strings.EqualFold(token.(string), "native_unit_movement_version") {
			var version string
			if selector || token.(string) != "native_unit_movement_version" || json.Unmarshal(value, &version) != nil || version != NativeUnitMovementVersion {
				return fmt.Errorf("ambiguous/unsupported native movement selector")
			}
			selector = true
		}
		if strings.EqualFold(token.(string), "records") {
			records = true
		}
		if !strings.EqualFold(token.(string), "units") {
			continue
		}
		unitArrays++
		noncanonicalUnits = noncanonicalUnits || token.(string) != "units"
		var units []json.RawMessage
		if json.Unmarshal(value, &units) != nil {
			continue
		}
		for _, unit := range units {
			d := json.NewDecoder(bytes.NewReader(unit))
			token, err := d.Token()
			if err != nil || token != json.Delim('{') {
				continue
			}
			count := 0
			settlementCount := 0
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				var field json.RawMessage
				if err := d.Decode(&field); err != nil {
					return err
				}
				// Share the existing unit-table envelope traversal rather than add
				// another full rules JSON scan for independent settlement traits.
				if strings.EqualFold(key.(string), "native_settlement") {
					found = true
					settlementCount++
					if settlementCount > 1 || key.(string) != "native_settlement" || bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
						return fmt.Errorf("duplicate/null/noncanonical native settlement profile")
					}
					var profile RuntimeNativeUnitSettlement
					if err := json.Unmarshal(field, &profile); err != nil {
						return err
					}
					continue
				}
				if !strings.EqualFold(key.(string), "native_movement") {
					continue
				}
				found = true
				count++
				if count > 1 || key.(string) != "native_movement" {
					return fmt.Errorf("duplicate/noncanonical native unit movement profile")
				}
				if err := validateNativeUnitMovementProfileJSON(field); err != nil {
					return err
				}
			}
		}
	}
	if (found || selector) && (unitArrays > 1 || records || noncanonicalUnits) {
		return fmt.Errorf("ambiguous native unit source table")
	}
	return nil
}
