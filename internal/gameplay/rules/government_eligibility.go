package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const OriginalGovernmentEligibilityVersion = "ctp2-source-government-eligibility-v1"

// Existing enable-advance/city-threshold fields become source facts only when
// this optional profile explicitly supplies the complete obsolete-advance list.
// Old nil profiles are unknown, never proof that no obsolete advances exist.
type RuntimeGovernmentEligibility struct {
	Version    string   `json:"version"`
	ObsoleteBy []string `json:"obsolete_by"`
}

func (p *RuntimeGovernmentEligibility) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("government eligibility must be an object")
	}
	var next RuntimeGovernmentEligibility
	seen := map[string]bool{}
	for d.More() {
		keyToken, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := keyToken.(string)
		if !ok || seen[key] {
			return fmt.Errorf("invalid/duplicate government eligibility field")
		}
		seen[key] = true
		switch key {
		case "version":
			err = d.Decode(&next.Version)
		case "obsolete_by":
			err = d.Decode(&next.ObsoleteBy)
		default:
			return fmt.Errorf("unknown government eligibility field %q", key)
		}
		if err != nil {
			return err
		}
	}
	if _, err = d.Token(); err != nil {
		return err
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		return fmt.Errorf("trailing government eligibility data")
	}
	if !seen["version"] || !seen["obsolete_by"] {
		return fmt.Errorf("missing government eligibility field")
	}
	if err := validateGovernmentEligibility(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateGovernmentEligibility(p *RuntimeGovernmentEligibility) error {
	if p == nil {
		return nil
	}
	if p.Version != OriginalGovernmentEligibilityVersion || p.ObsoleteBy == nil || len(p.ObsoleteBy) > 127 {
		return fmt.Errorf("unsupported/incomplete government eligibility")
	}
	seen := map[string]bool{}
	for _, id := range p.ObsoleteBy {
		if strings.TrimSpace(id) == "" || seen[id] {
			return fmt.Errorf("invalid/duplicate obsolete government advance")
		}
		seen[id] = true
	}
	return nil
}
func projectGovernmentEligibility(government RetailGovernment) *RuntimeGovernmentEligibility {
	record := RetailRawRecord{ID: government.ID, Fields: government.RawFields}
	return &RuntimeGovernmentEligibility{Version: OriginalGovernmentEligibilityVersion, ObsoleteBy: append([]string{}, record.Values("ObsoleteAdvance")...)}
}
