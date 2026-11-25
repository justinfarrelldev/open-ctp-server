package rules

import (
	"fmt"
	"math"
	"sort"
)

// The released NoWalls helper neither removed walls nor retained government
// scaling; its reduction branch computed an unused wall value (CTP-COMBAT-008).
// This explicit correction removes ONLY wall buildings, and bounds a negative
// additive feat's reduction by the positive GOVERNMENT-SCALED wall contribution.
const CorrectedCityWallPolicyVersion = "ctp2-corrected-city-walls-v1"

type RuntimeBuildingWallPolicy struct {
	Version   string `json:"version"`
	CityWalls bool   `json:"city_walls"`
}

func (p *RuntimeBuildingWallPolicy) UnmarshalJSON(raw []byte) error {
	var next RuntimeBuildingWallPolicy
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "city_walls": &next.CityWalls}, "city wall policy"); err != nil {
		return err
	}
	if err := validateBuildingWallPolicy(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateBuildingWallPolicy(p *RuntimeBuildingWallPolicy) error {
	if p != nil && p.Version != CorrectedCityWallPolicyVersion {
		return fmt.Errorf("unsupported corrected city wall policy")
	}
	return nil
}

type CityDefenseComponents struct {
	Total        float64
	WithoutWalls float64
	Walls        float64
}

func CorrectedCityDefenseComponents(government RuntimeGovernmentDefinition, buildings []RuntimeProduction) (CityDefenseComponents, bool, error) {
	var result CityDefenseComponents
	if err := validateGovernmentDefense(government); err != nil {
		return result, false, err
	}
	if len(buildings) > 64 {
		return result, false, fmt.Errorf("source effective defense exceeds building mask")
	}
	known := government.OriginalDefense != nil && government.OriginalDefense.WallPolicyVersion == CorrectedCityWallPolicyVersion
	ordered := make([]RuntimeBuildingDefense, 0, len(buildings))
	ids := map[string]bool{}
	ordinals := map[int]bool{}
	for _, b := range buildings {
		if b.ID == "" || b.Kind != "building" || ids[b.ID] {
			return result, false, fmt.Errorf("invalid effective defense building")
		}
		ids[b.ID] = true
		if err := validateBuildingDefense(b.OriginalDefense); err != nil {
			return result, false, err
		}
		p := b.OriginalDefense
		if p == nil || p.WallPolicy == nil {
			known = false
			continue
		}
		if p.SourceIndex > 64 || ordinals[p.SourceIndex] {
			return result, false, fmt.Errorf("invalid source defense bit/ordinal")
		}
		ordinals[p.SourceIndex] = true
		ordered = append(ordered, *p)
	}
	if !known {
		return result, false, nil
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].SourceIndex < ordered[j].SourceIndex })
	for _, p := range ordered {
		result.Total += p.DefendersPercent
		if p.WallPolicy.CityWalls {
			result.Walls += p.DefendersPercent
		} else {
			result.WithoutWalls += p.DefendersPercent
		}
		for _, v := range []float64{result.Total, result.Walls, result.WithoutWalls} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return CityDefenseComponents{}, false, fmt.Errorf("source defense component sum is nonfinite")
			}
		}
	}
	result.Total *= government.DefenseCoef
	result.Walls *= government.DefenseCoef
	result.WithoutWalls *= government.DefenseCoef
	for _, v := range []float64{result.Total, result.Walls, result.WithoutWalls} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return CityDefenseComponents{}, false, fmt.Errorf("source defense component product is nonfinite")
		}
	}
	return result, true, nil
}

// reduction is an amount to REMOVE, not a percent or a bonus to the whole city.
// Ignore-walls wins over reduction. A zero reduction preserves Total's exact
// original DB-order sum rather than regrouping wall and nonwall floating sums.
func (c CityDefenseComponents) WithWallPolicy(ignoreWalls bool, reduction float64) (float64, error) {
	for _, v := range []float64{c.Total, c.Walls, c.WithoutWalls, reduction} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("nonfinite city wall policy")
		}
	}
	if reduction < 0 {
		return 0, fmt.Errorf("negative wall removal amount")
	}
	if ignoreWalls {
		return c.WithoutWalls, nil
	}
	result := c.Total - min(max(c.Walls, 0), reduction)
	if math.IsNaN(result) || math.IsInf(result, 0) {
		return 0, fmt.Errorf("corrected city wall result is nonfinite")
	}
	return result, nil
}
