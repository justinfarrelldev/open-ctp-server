package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// This opt-in timing pin maps the supported native country/city/diplomatic
// management bodies to the current ordinary phase. It is NOT AI activation or
// permission to execute physical orders outside their normal queue/subturn.
const OriginalManagementTimingVersion = "ctp2-source-management-timing-v1"

func validateManagementTimingJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen := false
	records := false
	version := ""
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
		if !strings.EqualFold(key.(string), "management_timing_version") {
			continue
		}
		if seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("duplicate/null management timing version")
		}
		seen = true
		if err := json.Unmarshal(value, &version); err != nil {
			return err
		}
		if version != "" && version != OriginalManagementTimingVersion {
			return fmt.Errorf("unsupported management timing version")
		}
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing management timing rules")
	}
	if records && seen {
		return fmt.Errorf("management timing requires explicit runtime projection")
	}
	return nil
}
