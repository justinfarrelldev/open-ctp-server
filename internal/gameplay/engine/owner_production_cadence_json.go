package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// A conservative presence hint only. Escaped/non-ASCII input always retains the
// structural guard. Typed decode and semantic admission remain mandatory.
func cityProductionMetadataJSONAbsent(raw []byte) bool {
	for _, c := range raw {
		if c == '\\' || c >= 0x80 {
			return false
		}
	}
	keys := [...]string{"paid_rush", "production_baseline"}
	for n, c := range raw {
		if c != 'p' && c != 'P' {
			continue
		}
		for _, key := range keys {
			if n+len(key) <= len(raw) && bytes.EqualFold(raw[n:n+len(key)], []byte(key)) {
				return false
			}
		}
	}
	return true
}

// Production metadata must not be shadowed by another field or cities envelope.
func validateCityProductionMetadataJSON(raw []byte) error {
	if cityProductionMetadataJSONAbsent(raw) {
		return nil
	}
	return checkCityProductionMetadataObject(raw)
}

func checkCityProductionMetadataObject(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("city production metadata requires state object")
	}
	cityCount := 0
	alias := false
	selected := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := key.(string)
		if !strings.EqualFold(name, "cities") {
			continue
		}
		cityCount++
		alias = alias || name != "cities"
		var cities []json.RawMessage
		if err := json.Unmarshal(value, &cities); err != nil {
			return err
		}
		for _, city := range cities {
			child := json.NewDecoder(bytes.NewReader(city))
			if token, err := child.Token(); err != nil || token != json.Delim('{') {
				return fmt.Errorf("city production metadata requires city object")
			}
			seenPaid, seenBaseline := false, false
			for child.More() {
				token, err := child.Token()
				if err != nil {
					return err
				}
				var value json.RawMessage
				if err := child.Decode(&value); err != nil {
					return err
				}
				name := token.(string)
				var canonical string
				var seen *bool
				switch {
				case strings.EqualFold(name, "paid_rush"):
					canonical, seen = "paid_rush", &seenPaid
				case strings.EqualFold(name, "production_baseline"):
					canonical, seen = "production_baseline", &seenBaseline
				default:
					continue
				}
				if *seen || name != canonical || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
					return fmt.Errorf("ambiguous city production metadata")
				}
				*seen, selected = true, true
			}
		}
	}
	if selected && (cityCount != 1 || alias) {
		return fmt.Errorf("city production metadata discarded by city envelope")
	}
	return nil
}
