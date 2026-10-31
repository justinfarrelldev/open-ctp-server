package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
)

const NativeReadinessMaterialVersion = "ctp2-source-readiness-material-v1"

type NativeReadinessMaterialUnit struct {
	ID             string `json:"id"`
	SourceIndex    int    `json:"source_index"`
	ShieldHunger   int32  `json:"shield_hunger"`
	NeedsNoSupport bool   `json:"needs_no_support"`
}
type NativeReadinessMaterialGovernment struct {
	ID          string  `json:"id"`
	SourceIndex int     `json:"source_index"`
	Peace       float64 `json:"peace"`
	Alert       float64 `json:"alert"`
	War         float64 `json:"war"`
	Support     float64 `json:"support"`
}

// Raw support getters live here; SpecialForces remains the sole exact HP trait,
// and Professional remains the live Unit.NativeHealth flag, never a DB bit.
type RuntimeNativeReadinessMaterial struct {
	Version              string                              `json:"version"`
	UnitSourceHash       string                              `json:"unit_source_hash"`
	GovernmentSourceHash string                              `json:"government_source_hash"`
	Units                []NativeReadinessMaterialUnit       `json:"units"`
	Governments          []NativeReadinessMaterialGovernment `json:"governments"`
}

func (p *RuntimeNativeReadinessMaterial) UnmarshalJSON(raw []byte) error {
	type plain RuntimeNativeReadinessMaterial
	var next plain
	if err := nativeJSONShape(raw, reflect.TypeOf(next)); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	*p = RuntimeNativeReadinessMaterial(next)
	return nil
}
func (p *RuntimeNativeReadinessMaterial) Unit(id string) (NativeReadinessMaterialUnit, bool) {
	if p != nil {
		for _, row := range p.Units {
			if row.ID == id {
				return row, true
			}
		}
	}
	return NativeReadinessMaterialUnit{}, false
}
func (p *RuntimeNativeReadinessMaterial) Government(id string) (NativeReadinessMaterialGovernment, bool) {
	if p != nil {
		for _, row := range p.Governments {
			if row.ID == id {
				return row, true
			}
		}
	}
	return NativeReadinessMaterialGovernment{}, false
}

func ImportNativeReadinessMaterial(directory string, runtime RuntimeRules) (*RuntimeNativeReadinessMaterial, error) {
	p := &RuntimeNativeReadinessMaterial{Version: NativeReadinessMaterialVersion, Units: []NativeReadinessMaterialUnit{}, Governments: []NativeReadinessMaterialGovernment{}}
	for _, kind := range []string{"unit", "government"} {
		name, prefix := "Units.txt", "UNIT_"
		if kind == "government" {
			name, prefix = "govern.txt", "GOVERNMENT_"
		}
		raw, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(raw)
		hash := hex.EncodeToString(sum[:])
		records, err := ParseRetailRawRecords(name, raw, RetailCatalog{Kind: kind, Prefixes: []string{prefix}})
		if err != nil {
			return nil, err
		}
		if kind == "unit" {
			p.UnitSourceHash = hash
		} else {
			p.GovernmentSourceHash = hash
		}
		for n, r := range records {
			if kind == "unit" {
				row := NativeReadinessMaterialUnit{ID: r.ID, SourceIndex: n}
				raw, known, err := nativeSourceScalar(r, "ShieldHunger")
				if err != nil {
					return nil, err
				}
				if known {
					v, err := strconv.ParseInt(raw, 10, 32)
					if err != nil {
						return nil, err
					}
					row.ShieldHunger = int32(v)
				}
				seen := false
				for _, f := range r.Fields {
					if f.Key == "NeedsNoSupport" {
						if seen || len(f.Values) != 0 || len(f.Fields) != 0 {
							return nil, fmt.Errorf("ambiguous source NeedsNoSupport")
						}
						seen = true
						row.NeedsNoSupport = true
					}
				}
				p.Units = append(p.Units, row)
			} else {
				row := NativeReadinessMaterialGovernment{ID: r.ID, SourceIndex: n}
				for name, target := range map[string]*float64{"ReadyPeaceCoef": &row.Peace, "ReadyAlertCoef": &row.Alert, "ReadyWarCoef": &row.War, "SupportCoef": &row.Support} {
					raw, known, err := nativeSourceScalar(r, name)
					if err != nil {
						return nil, err
					}
					if known {
						v, err := strconv.ParseFloat(raw, 64)
						if err != nil {
							return nil, err
						}
						*target = v
					}
				}
				p.Governments = append(p.Governments, row)
			}
		}
	}
	if err := validateNativeReadinessMaterial(p, runtime); err != nil {
		return nil, err
	}
	return p, nil
}
func validateNativeReadinessMaterial(p *RuntimeNativeReadinessMaterial, runtime RuntimeRules) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeReadinessMaterialVersion || !validOriginalAIHash(p.UnitSourceHash) || !validOriginalAIHash(p.GovernmentSourceHash) || p.Units == nil || p.Governments == nil || len(p.Units) != len(runtime.Units) || len(p.Governments) != len(runtime.Governments) || len(p.Units) > 1<<20 || len(p.Governments) > 16384 {
		return fmt.Errorf("invalid raw readiness material closure")
	}
	seen := map[string]bool{}
	for n, row := range p.Units {
		_, known := runtime.Unit(row.ID)
		if !known || seen[row.ID] || row.SourceIndex != n {
			return fmt.Errorf("invalid raw readiness unit reference/order")
		}
		seen[row.ID] = true
	}
	seen = map[string]bool{}
	for n, row := range p.Governments {
		_, known := runtime.Government(row.ID)
		if !known || seen[row.ID] || row.SourceIndex != n {
			return fmt.Errorf("invalid raw readiness government reference/order")
		}
		seen[row.ID] = true
		for _, v := range []float64{row.Peace, row.Alert, row.War, row.Support} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("nonfinite raw readiness material coefficient")
			}
		}
	}
	return nil
}
