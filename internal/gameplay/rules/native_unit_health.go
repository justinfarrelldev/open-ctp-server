package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
)

const NativeUnitHealthVersion = "ctp2-source-unit-health-v1"

// The base source maximum is an integer getter; MaxHPr is independently stored
// by UnitRecord (default1.0), not necessarily the reciprocal of that maximum.
type RuntimeNativeUnitHealth struct {
	MaximumReciprocalDeclared bool    `json:"maximum_reciprocal_declared"`
	SpecialForces             bool    `json:"special_forces"`
	Version                   string  `json:"version"`
	UnitID                    string  `json:"unit_id"`
	SourceSHA256              string  `json:"source_sha256"`
	SourceIndex               int     `json:"source_index"`
	Maximum                   int     `json:"maximum"`
	MaximumReciprocal         float64 `json:"maximum_reciprocal"`
}

func (p *RuntimeNativeUnitHealth) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeUnitHealth
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "unit_id": &next.UnitID, "source_sha256": &next.SourceSHA256, "source_index": &next.SourceIndex, "maximum": &next.Maximum, "maximum_reciprocal": &next.MaximumReciprocal, "special_forces": &next.SpecialForces, "maximum_reciprocal_declared": &next.MaximumReciprocalDeclared}, "native unit HP"); err != nil {
		return err
	}
	if err := ValidateNativeUnitHealth(&next, next.UnitID); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateNativeUnitHealth(p *RuntimeNativeUnitHealth, id string) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeUnitHealthVersion || p.UnitID == "" || p.UnitID != id || !validOriginalAIHash(p.SourceSHA256) || p.SourceIndex < 0 || p.SourceIndex >= 1<<20 || p.Maximum < 0 || p.Maximum > math.MaxInt32 || (!p.MaximumReciprocalDeclared && p.MaximumReciprocal != 1) || p.MaximumReciprocal < 0 || math.IsNaN(p.MaximumReciprocal) || math.IsInf(p.MaximumReciprocal, 0) {
		return fmt.Errorf("invalid native unit HP profile")
	}
	return nil
}
func CompileNativeUnitHealth(raw []byte) ([]RuntimeNativeUnitHealth, error) {
	if len(raw) == 0 || len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("native unit HP source exceeds bound")
	}
	records, err := ParseRetailRawRecords("Units.txt", raw, RetailCatalog{Kind: "unit", Prefixes: []string{"UNIT_"}})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 || len(records) >= 1<<20 {
		return nil, fmt.Errorf("native unit HP source records unavailable")
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	out := make([]RuntimeNativeUnitHealth, 0, len(records))
	for n, record := range records {
		p := RuntimeNativeUnitHealth{Version: NativeUnitHealthVersion, UnitID: record.ID, SourceSHA256: hash, SourceIndex: n, MaximumReciprocal: 1}
		seen := map[string]bool{}
		for _, field := range record.Fields {
			if field.Key == "IsSpecialForces" {
				if seen[field.Key] || len(field.Values) != 0 || len(field.Fields) != 0 {
					return nil, fmt.Errorf("ambiguous source special-forces flag")
				}
				seen[field.Key] = true
				p.SpecialForces = true
				continue
			}
			if field.Key != "MaxHP" && field.Key != "MaxHPr" {
				continue
			}
			if seen[field.Key] || len(field.Values) != 1 || len(field.Fields) != 0 {
				return nil, fmt.Errorf("ambiguous native unit HP source %s", record.ID)
			}
			seen[field.Key] = true
			if field.Key == "MaxHP" {
				v, e := strconv.ParseInt(field.Values[0], 10, 32)
				if e != nil {
					return nil, e
				}
				p.Maximum = int(v)
			} else {
				v, e := strconv.ParseFloat(field.Values[0], 64)
				if e != nil {
					return nil, e
				}
				p.MaximumReciprocal = v
				p.MaximumReciprocalDeclared = true
			}
		}
		if !seen["MaxHP"] {
			return nil, fmt.Errorf("missing required source MaxHP for %s", record.ID)
		}
		if err := ValidateNativeUnitHealth(&p, p.UnitID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func validateNativeUnitHealthRuntime(runtime RuntimeRules) error {
	if runtime.NativeUnitHealthVersion != "" && (runtime.NativeUnitHealthVersion != NativeUnitHealthVersion || runtime.NativePhysicalOrderVersion != NativePhysicalOrderVersion) {
		return fmt.Errorf("native exact HP requires actual physical birth history")
	}
	for _, unit := range runtime.Units {
		if err := ValidateNativeUnitHealth(unit.NativeHealth, unit.ID); err != nil {
			return err
		}
		if runtime.NativeUnitHealthVersion == "" {
			if unit.NativeHealth != nil {
				return fmt.Errorf("unselected native HP trait")
			}
			continue
		}
		if unit.NativeHealth == nil || unit.SourceIndex != unit.NativeHealth.SourceIndex+1 {
			return fmt.Errorf("native HP source unit ordinal unavailable")
		}
	}
	return nil
}
