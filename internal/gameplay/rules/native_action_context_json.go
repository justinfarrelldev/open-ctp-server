package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func validateNativeActionContextJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil
	}
	seen := false
	records := false
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if strings.EqualFold(key.(string), "records") {
			records = true
		}
		if !strings.EqualFold(key.(string), "native_action_context") {
			continue
		}
		if seen {
			return fmt.Errorf("duplicate native action context")
		}
		seen = true
		fields, err := nativeActionObject(value)
		if err != nil {
			return err
		}
		if err := requireNativeActionFields(fields, "version", "const_source_sha256", "building_source_sha256", "floats", "ints", "buildings"); err != nil {
			return err
		}
		for _, kind := range []string{"floats", "ints"} {
			if _, err := nativeActionObject(fields[kind]); err != nil {
				return err
			}
		}
		var buildings []json.RawMessage
		if err := json.Unmarshal(fields["buildings"], &buildings); err != nil || buildings == nil {
			return fmt.Errorf("native context building array missing")
		}
		for _, building := range buildings {
			entry, err := nativeActionObject(building)
			if err != nil {
				return err
			}
			if err := requireNativeActionFields(entry, "id", "source_index", "fields"); err != nil {
				return err
			}
			if _, err := nativeActionObject(entry["fields"]); err != nil {
				return err
			}
		}
		d := json.NewDecoder(bytes.NewReader(value))
		d.DisallowUnknownFields()
		var p RuntimeNativeActionContext
		if err := d.Decode(&p); err != nil {
			return err
		}
		if err := ValidateRuntimeNativeActionContext(&p); err != nil {
			return err
		}
	}
	if seen && records {
		return fmt.Errorf("native action context requires explicit runtime projection")
	}
	return nil
}
