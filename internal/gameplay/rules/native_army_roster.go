package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeArmyRosterVersion = "ctp2-source-actor-armies-v1"

func validateNativeArmyRosterJSON(raw []byte) error {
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
		if !strings.EqualFold(key.(string), "native_army_roster_version") {
			continue
		}
		if key != "native_army_roster_version" || seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("duplicate/null actor army roster profile")
		}
		seen = true
		var version string
		if json.Unmarshal(value, &version) != nil || version != NativeArmyRosterVersion {
			return fmt.Errorf("unsupported actor army roster profile")
		}
	}
	if records && seen {
		return fmt.Errorf("actor army roster guard requires explicit runtime projection")
	}
	return nil
}
