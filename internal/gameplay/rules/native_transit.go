package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeTransitVersion = "ctp2-source-unit-transit-v1"

func validateNativeTransitJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if _, err := d.Token(); err != nil {
		return err
	}
	seen := false
	records := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if key == "records" {
			records = true
		}
		if !strings.EqualFold(key.(string), "native_transit_version") {
			continue
		}
		if key != "native_transit_version" || seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("duplicate/null native unit transit profile")
		}
		seen = true
		var version string
		if json.Unmarshal(value, &version) != nil || version != NativeTransitVersion {
			return fmt.Errorf("unsupported native unit transit profile")
		}
	}
	if records && seen {
		return fmt.Errorf("native unit transit guard requires explicit runtime projection")
	}
	return nil
}
