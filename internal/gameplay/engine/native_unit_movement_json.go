package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func validateNativeUnitMovementStateJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	arrays, found := 0, false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		var field json.RawMessage
		if err := d.Decode(&field); err != nil {
			return err
		}
		if !strings.EqualFold(token.(string), "units") {
			continue
		}
		arrays++
		var units []json.RawMessage
		if json.Unmarshal(field, &units) != nil {
			continue
		}
		for _, rawUnit := range units {
			u := json.NewDecoder(bytes.NewReader(rawUnit))
			token, err := u.Token()
			if err != nil || token != json.Delim('{') {
				continue
			}
			seen := false
			for u.More() {
				key, err := u.Token()
				if err != nil {
					return err
				}
				var value json.RawMessage
				if err := u.Decode(&value); err != nil {
					return err
				}
				if !strings.EqualFold(key.(string), "native_movement") {
					continue
				}
				if seen || key.(string) != "native_movement" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
					return fmt.Errorf("ambiguous/null native unit movement")
				}
				var hp NativeUnitMovement
				if err := json.Unmarshal(value, &hp); err != nil {
					return err
				}
				seen, found = true, true
			}
		}
	}
	if found && arrays > 1 {
		return fmt.Errorf("duplicate native movement unit envelope")
	}
	return nil
}
