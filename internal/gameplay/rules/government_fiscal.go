package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
)

const OriginalGovernmentFiscalVersion = "ctp2-source-government-fiscal-v1"

// The raw source fraction is retained, not reconstructed from the legacy rounded
// MaxSciencePercent. Fractional-percent limits cannot be certified as exact
// integer ordinary command semantics merely because an old projection rounded.
type RuntimeGovernmentFiscal struct {
	Version        string  `json:"version"`
	MaxScienceRate float64 `json:"max_science_rate"`
}

func (p *RuntimeGovernmentFiscal) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("government fiscal limits must be an object")
	}
	seen := map[string]bool{}
	var next RuntimeGovernmentFiscal
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return fmt.Errorf("duplicate/invalid government fiscal field")
		}
		seen[key] = true
		switch key {
		case "version":
			err = d.Decode(&next.Version)
		case "max_science_rate":
			var value *float64
			err = d.Decode(&value)
			if err == nil {
				if value == nil {
					return fmt.Errorf("null government fiscal cap")
				}
				next.MaxScienceRate = *value
			}
		default:
			return fmt.Errorf("unknown government fiscal field")
		}
		if err != nil {
			return err
		}
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing government fiscal data")
	}
	if !seen["version"] || !seen["max_science_rate"] {
		return fmt.Errorf("missing government fiscal field")
	}
	if err := validateGovernmentFiscal(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateGovernmentFiscal(p *RuntimeGovernmentFiscal) error {
	if p == nil {
		return nil
	}
	if p.Version != OriginalGovernmentFiscalVersion || math.IsNaN(p.MaxScienceRate) || math.IsInf(p.MaxScienceRate, 0) || p.MaxScienceRate < 0 || p.MaxScienceRate > 1 {
		return fmt.Errorf("unsupported/invalid native government fiscal limits")
	}
	return nil
}
func projectGovernmentFiscal(government RetailGovernment) *RuntimeGovernmentFiscal {
	record := RetailRawRecord{ID: government.ID, Fields: government.RawFields}
	raw := record.FirstValue("MaxScienceRate")
	if raw == "" {
		return nil
	}
	rate, err := strconv.ParseFloat(raw, 64)
	if err != nil || rate != government.MaxScienceRate {
		return nil
	}
	profile := &RuntimeGovernmentFiscal{Version: OriginalGovernmentFiscalVersion, MaxScienceRate: rate}
	if validateGovernmentFiscal(profile) != nil {
		return nil
	}
	return profile
}
func (p *RuntimeGovernmentFiscal) ExactSciencePercent() (int, bool) {
	if p == nil || validateGovernmentFiscal(p) != nil {
		return 0, false
	}
	percent := int(math.Round(p.MaxScienceRate * 100))
	if float64(percent)/100 != p.MaxScienceRate {
		return 0, false
	}
	return percent, true
}
