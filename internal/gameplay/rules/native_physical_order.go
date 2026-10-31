package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativePhysicalOrderVersion = "ctp2-source-physical-rosters-v1"

func validateNativePhysicalOrderJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if _, err := d.Token(); err != nil {
		return err
	}
	seen := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if !strings.EqualFold(key.(string), "native_physical_order_version") {
			continue
		}
		if seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("duplicate/null physical roster profile")
		}
		seen = true
		var version string
		if json.Unmarshal(value, &version) != nil || version != NativePhysicalOrderVersion {
			return fmt.Errorf("unsupported physical roster profile")
		}
	}
	return nil
}
