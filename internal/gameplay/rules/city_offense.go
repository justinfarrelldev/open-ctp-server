package rules

import (
	"encoding/json"
	"fmt"
	"math"
)

// Explicit corrected policy excludes released water/air accessor copy-paste bugs
// (CTP-COMBAT-007). Raw doubles are not legacy integer combat percentage effects.
const OriginalCityOffenseVersion = "ctp2-corrected-city-offense-v1"

type RuntimeBuildingOffense struct {
	Version     string  `json:"version"`
	SourceIndex int     `json:"source_index"`
	Land        float64 `json:"land"`
	Water       float64 `json:"water"`
	Air         float64 `json:"air"`
}

func (p *RuntimeBuildingOffense) UnmarshalJSON(raw []byte) error {
	var next RuntimeBuildingOffense
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "source_index": &next.SourceIndex, "land": &next.Land, "water": &next.Water, "air": &next.Air}, "city offense"); err != nil {
		return err
	}
	if err := validateBuildingOffense(&next); err != nil {
		return err
	}
	*p = next
	return nil
}

var _ json.Unmarshaler = (*RuntimeBuildingOffense)(nil)

func validateBuildingOffense(p *RuntimeBuildingOffense) error {
	if p == nil {
		return nil
	}
	if p.Version != OriginalCityOffenseVersion || p.SourceIndex < 1 || p.SourceIndex > 1<<20 {
		return fmt.Errorf("invalid source city offense identity")
	}
	for _, v := range []float64{p.Land, p.Water, p.Air} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("nonfinite source city offense")
		}
	}
	return nil
}
func validateRuntimeCityOffense(production []RuntimeProduction) error {
	ordinals := map[int]bool{}
	for _, b := range production {
		if err := validateBuildingOffense(b.OriginalOffense); err != nil {
			return err
		}
		if b.OriginalOffense != nil {
			if b.OriginalDefense != nil && b.OriginalDefense.SourceIndex != b.OriginalOffense.SourceIndex {
				return fmt.Errorf("source building offense/defense ordinal mismatch")
			}
			if b.Kind != "building" || ordinals[b.OriginalOffense.SourceIndex] {
				return fmt.Errorf("source city offense kind/ordinal collision")
			}
			ordinals[b.OriginalOffense.SourceIndex] = true
		}
	}
	return nil
}

// CorrectedCityOffenseBonus mirrors CityData::GetOffenseBonus's independent
// DEFENDER movement flags and category maxima over ACTUAL effective buildings.
// Missing legacy profile/mask remains unknown; known zero is not missing data.
func CorrectedCityOffenseBonus(mobility *RuntimeUnitMobility, buildings []RuntimeProduction) (float64, bool, error) {
	if err := ValidateRuntimeUnitMobility(mobility); err != nil {
		return 0, false, err
	}
	if len(buildings) > 64 {
		return 0, false, fmt.Errorf("effective city offense mask exceeds source bound")
	}
	known := mobility != nil
	ids := map[string]bool{}
	ordinals := map[int]bool{}
	land, water, air := 0.0, 0.0, 0.0
	for _, b := range buildings {
		if b.ID == "" || b.Kind != "building" || ids[b.ID] {
			return 0, false, fmt.Errorf("invalid effective offense building")
		}
		ids[b.ID] = true
		if err := validateBuildingOffense(b.OriginalOffense); err != nil {
			return 0, false, err
		}
		p := b.OriginalOffense
		if p == nil {
			known = false
			continue
		}
		if p.SourceIndex > 64 {
			return 0, false, fmt.Errorf("effective source offense bit exceeds 64-bit mask")
		}
		if ordinals[p.SourceIndex] {
			return 0, false, fmt.Errorf("effective offense ordinal collision")
		}
		ordinals[p.SourceIndex] = true
		land = max(land, p.Land)
		water = max(water, p.Water)
		air = max(air, p.Air)
	}
	if !known {
		return 0, false, nil
	}
	bonus := 0.0
	mask := mobility.Movement
	if mask&(NativeMoveLand|NativeMoveMountain) != 0 {
		bonus += land
	}
	if mask&(NativeMoveSea|NativeMoveShallowWater) != 0 {
		bonus += water
	}
	if mask&NativeMoveAir != 0 {
		bonus += air
	}
	if math.IsNaN(bonus) || math.IsInf(bonus, 0) {
		return 0, false, fmt.Errorf("source city offense sum is nonfinite")
	}
	return bonus, true, nil
}
