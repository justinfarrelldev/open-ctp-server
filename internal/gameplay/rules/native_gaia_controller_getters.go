package rules

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// NativeGaiaObjectGetters is the complete optional getter closure used by
// GaiaController. Source callers initialize absent numeric fields to zero.
// A missing compartment in an old pin is UNKNOWN, not that source default.
// Counts/radii are bounded before the original signed16 narrowing.
type NativeGaiaObjectGetters struct {
	MinNeeded  int32  `json:"min_needed"`
	MaxNeeded  int32  `json:"max_needed"`
	MinRadius  int32  `json:"min_radius"`
	MaxRadius  int32  `json:"max_radius"`
	BuildingID string `json:"building_id"`
	WonderID   string `json:"wonder_id"`
}

func (p *NativeGaiaObjectGetters) UnmarshalJSON(raw []byte) error {
	var next NativeGaiaObjectGetters
	if err := decodeRequiredRuntimeObject(raw, map[string]any{
		"min_needed": &next.MinNeeded, "max_needed": &next.MaxNeeded,
		"min_radius": &next.MinRadius, "max_radius": &next.MaxRadius,
		"building_id": &next.BuildingID, "wonder_id": &next.WonderID,
	}, "source Gaia getters"); err != nil {
		return err
	}
	if err := validateNativeGaiaObjectGetters(&next); err != nil {
		return err
	}
	*p = next
	return nil
}

func validateNativeGaiaObjectGetters(p *NativeGaiaObjectGetters) error {
	for _, v := range []int32{p.MinNeeded, p.MaxNeeded, p.MinRadius, p.MaxRadius} {
		if v < 0 || v > math.MaxInt16 {
			return fmt.Errorf("source Gaia getter outside nonnegative signed16 range")
		}
	}
	if p.BuildingID != "" && !strings.HasPrefix(p.BuildingID, "IMPROVE_") || p.WonderID != "" && !strings.HasPrefix(p.WonderID, "WONDER_") {
		return fmt.Errorf("invalid source Gaia object reference")
	}
	return nil
}

func compileNativeGaiaObjectGetters(fields []RetailRawField) (*NativeGaiaObjectGetters, error) {
	p := &NativeGaiaObjectGetters{}
	seen := map[string]bool{}
	numeric := map[string]*int32{"MinNeeded": &p.MinNeeded, "MaxNeeded": &p.MaxNeeded, "MinRadius": &p.MinRadius, "MaxRadius": &p.MaxRadius}
	for _, f := range fields {
		target, number := numeric[f.Key]
		if !number && f.Key != "Building" && f.Key != "Wonder" {
			continue
		}
		if seen[f.Key] || len(f.Values) != 1 || len(f.Fields) != 0 {
			return nil, fmt.Errorf("ambiguous source Gaia getter %s", f.Key)
		}
		seen[f.Key] = true
		if number {
			v, err := strconv.ParseInt(f.Values[0], 10, 32)
			if err != nil {
				return nil, err
			}
			*target = int32(v)
		} else if f.Key == "Building" {
			p.BuildingID = f.Values[0]
		} else {
			p.WonderID = f.Values[0]
		}
	}
	return p, validateNativeGaiaObjectGetters(p)
}
