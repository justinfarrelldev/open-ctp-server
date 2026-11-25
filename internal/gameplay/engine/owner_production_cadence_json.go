package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// A conservative presence hint only. Escaped/non-ASCII input always retains the
// structural guard. Typed decode and semantic admission remain mandatory.
func cityPaidRushJSONAbsent(raw []byte) bool {
	for _, c := range raw {
		if c == '\\' || c >= 0x80 {
			return false
		}
	}
	key := []byte("paid_rush")
	for n := 0; n+len(key) <= len(raw); n++ {
		if (raw[n] == 'p' || raw[n] == 'P') && bytes.EqualFold(raw[n:n+len(key)], key) {
			return false
		}
	}
	return true
}

// The paid marker must not be shadowed by another field or cities envelope.
func validateCityPaidRushJSON(raw []byte) error {
	if cityPaidRushJSONAbsent(raw) {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("paid purchase requires state object")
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
				return fmt.Errorf("paid purchase requires city object")
			}
			seen := false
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
				if !strings.EqualFold(name, "paid_rush") {
					continue
				}
				if seen || name != "paid_rush" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
					return fmt.Errorf("ambiguous paid purchase marker")
				}
				seen, selected = true, true
			}
		}
	}
	if selected && (cityCount != 1 || alias) {
		return fmt.Errorf("paid purchase discarded by city envelope")
	}
	return nil
}
