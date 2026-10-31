package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func nativeActionObject(raw json.RawMessage) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("native action object required")
	}
	fields := map[string]json.RawMessage{}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok || seen[strings.ToLower(key)] {
			return nil, fmt.Errorf("duplicate native action object key")
		}
		seen[strings.ToLower(key)] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, fmt.Errorf("null native action metadata")
		}
		fields[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("trailing native action metadata")
	}
	return fields, nil
}
func requireNativeActionFields(fields map[string]json.RawMessage, names ...string) error {
	for _, name := range names {
		if _, ok := fields[name]; !ok {
			return fmt.Errorf("missing explicit native action field %s", name)
		}
	}
	return nil
}
func validateNativeActionProfileJSON(raw json.RawMessage) error {
	fields, err := nativeActionObject(raw)
	if err != nil {
		return err
	}
	if err := requireNativeActionFields(fields, "version", "unit_id", "source_index", "source_sha256", "blocks"); err != nil {
		return err
	}
	var blocks []json.RawMessage
	if err := json.Unmarshal(fields["blocks"], &blocks); err != nil || blocks == nil {
		return fmt.Errorf("native action blocks must be explicit array")
	}
	if len(blocks) > len(nativeActionLayouts) {
		return fmt.Errorf("native action block count exceeds source schema")
	}
	for _, block := range blocks {
		members, err := nativeActionObject(block)
		if err != nil {
			return err
		}
		if err := requireNativeActionFields(members, "name", "source_ordinal", "admission"); err != nil {
			return err
		}
		for _, kind := range []string{"floats", "ints"} {
			rawValues, present := members[kind]
			if !present {
				continue
			}
			values, err := nativeActionObject(rawValues)
			if err != nil {
				return err
			}
			for _, rawValue := range values {
				coefficient, err := nativeActionObject(rawValue)
				if err != nil {
					return err
				}
				if err := requireNativeActionFields(coefficient, "value"); err != nil {
					return err
				}
			}
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var profile RuntimeNativeUnitActions
	if err := decoder.Decode(&profile); err != nil {
		return err
	}
	return ValidateRuntimeNativeUnitActions(&profile, profile.UnitID)
}

// Only the new optional metadata gains strict byte admission. Legacy unit JSON
// keeps its prior decoder behavior; null/duplicate new profiles cannot disappear
// into old nil pointers or a repeated units-array envelope.
func validateNativeUnitActionsJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	unitArrays := 0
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
		if strings.EqualFold(token.(string), "records") {
			records = true
		}
		if !strings.EqualFold(token.(string), "units") {
			continue
		}
		unitArrays++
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
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				var field json.RawMessage
				if err := d.Decode(&field); err != nil {
					return err
				}
				if !strings.EqualFold(key.(string), "native_actions") {
					continue
				}
				found = true
				count++
				if count > 1 {
					return fmt.Errorf("duplicate native unit action profile")
				}
				if err := validateNativeActionProfileJSON(field); err != nil {
					return err
				}
			}
		}
	}
	if found && (unitArrays > 1 || records) {
		return fmt.Errorf("ambiguous native unit source table")
	}
	return nil
}
