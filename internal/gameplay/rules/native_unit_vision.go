package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
)

const NativeUnitVisionRulesVersion = "ctp2-source-unit-vision-rules-v1"

type NativeUnitVisionRule struct {
	CityOrTrader bool    `json:"city_or_trader"`
	ID           string  `json:"id"`
	SourceIndex  int     `json:"source_index"`
	Radius       float64 `json:"radius"`
	VisionClass  uint32  `json:"vision_class"`
	CanSee       uint32  `json:"can_see"`
}
type RuntimeNativeUnitVision struct {
	Version      string                 `json:"version"`
	SourceSHA256 string                 `json:"source_sha256"`
	MaxRadius    float64                `json:"max_radius"`
	Units        []NativeUnitVisionRule `json:"units"`
}

func (p *NativeUnitVisionRule) UnmarshalJSON(raw []byte) error {
	var next NativeUnitVisionRule
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"id": &next.ID, "source_index": &next.SourceIndex, "radius": &next.Radius, "vision_class": &next.VisionClass, "can_see": &next.CanSee, "city_or_trader": &next.CityOrTrader}, "source unit vision rule"); err != nil {
		return err
	}
	*p = next
	return nil
}
func (p *RuntimeNativeUnitVision) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeUnitVision
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "source_sha256": &next.SourceSHA256, "max_radius": &next.MaxRadius, "units": &next.Units}, "source unit vision rules"); err != nil {
		return err
	}
	if err := ValidateNativeUnitVision(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateNativeUnitVision(p *RuntimeNativeUnitVision) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeUnitVisionRulesVersion || !validOriginalAIHash(p.SourceSHA256) || len(p.Units) == 0 || len(p.Units) > 1<<16 || math.IsNaN(p.MaxRadius) || math.IsInf(p.MaxRadius, 0) || p.MaxRadius < 0 || p.MaxRadius > 32766 {
		return fmt.Errorf("invalid source unit vision rules")
	}
	seen := map[string]bool{}
	maximum := float64(0)
	for i, u := range p.Units {
		if u.ID == "" || seen[u.ID] || u.SourceIndex != i || math.IsNaN(u.Radius) || math.IsInf(u.Radius, 0) || u.Radius < 0 || u.Radius > 32766 || u.VisionClass&^uint32(7) != 0 || u.CanSee&^uint32(7) != 0 {
			return fmt.Errorf("invalid/ambiguous source unit vision row")
		}
		seen[u.ID] = true
		maximum = math.Max(maximum, u.Radius)
	}
	if p.MaxRadius != maximum {
		return fmt.Errorf("source maximum vision range detached from catalogue")
	}
	return nil
}
func (p *RuntimeNativeUnitVision) Unit(id string) (NativeUnitVisionRule, bool) {
	if p == nil {
		return NativeUnitVisionRule{}, false
	}
	for _, u := range p.Units {
		if u.ID == id {
			return u, true
		}
	}
	return NativeUnitVisionRule{}, false
}
func CompileNativeUnitVision(raw []byte) (*RuntimeNativeUnitVision, error) {
	if len(raw) == 0 || len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("source unit vision byte bound")
	}
	tokens, err := lexRetailCTP2(string(raw), "Units.txt")
	if err != nil {
		return nil, err
	}
	depth := 0
	for i, token := range tokens {
		if depth == 1 && (token.value == "IsTrader" || token.value == "HasPopAndCanBuild") && i+1 < len(tokens) && tokens[i+1].value == "{" {
			return nil, fmt.Errorf("source physical-kind flag is a block")
		}
		if token.value == "{" {
			depth++
		}
		if token.value == "}" {
			depth--
		}
	}
	records, err := ParseRetailRawRecords("Units.txt", raw, RetailCatalog{Kind: "unit", Prefixes: []string{"UNIT_"}})
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(raw)
	p := &RuntimeNativeUnitVision{Version: NativeUnitVisionRulesVersion, SourceSHA256: hex.EncodeToString(hash[:]), Units: []NativeUnitVisionRule{}}
	bits := map[string]uint32{"Standard": 1, "Underwater": 2, "Stealth": 4}
	for i, record := range records {
		fields := record.FieldsByKey("VisionRange")
		if len(fields) != 1 || len(fields[0].Values) != 1 || len(fields[0].Fields) != 0 {
			return nil, fmt.Errorf("missing/ambiguous source unit vision radius")
		}
		radius, err := strconv.ParseFloat(fields[0].Values[0], 64)
		if err != nil {
			return nil, err
		}
		u := NativeUnitVisionRule{ID: record.ID, SourceIndex: i, Radius: radius}
		for _, key := range []string{"IsTrader", "HasPopAndCanBuild"} {
			fields := record.FieldsByKey(key)
			if len(fields) > 1 || len(fields) == 1 && (len(fields[0].Values) != 0 || len(fields[0].Fields) != 0) {
				return nil, fmt.Errorf("ambiguous source physical-kind flag")
			}
			u.CityOrTrader = u.CityOrTrader || len(fields) == 1
		}
		for _, group := range []struct {
			key    string
			target *uint32
		}{{"VisionClass", &u.VisionClass}, {"CanSee", &u.CanSee}} {
			for _, f := range record.FieldsByKey(group.key) {
				if len(f.Values) != 1 || len(f.Fields) != 0 {
					return nil, fmt.Errorf("invalid source vision class/detection flag")
				}
				bit, known := bits[f.Values[0]]
				if !known || *group.target&bit != 0 {
					return nil, fmt.Errorf("unknown/duplicate source vision class/detection flag")
				}
				*group.target |= bit
			}
		}
		p.Units = append(p.Units, u)
		p.MaxRadius = math.Max(p.MaxRadius, radius)
	}
	if err := ValidateNativeUnitVision(p); err != nil {
		return nil, err
	}
	return p, nil
}
