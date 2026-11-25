package rules

import (
	"fmt"
	"math"
	"sort"
)

const OriginalCityDefenseVersion = "ctp2-2003-city-defense-v1"

// Building bonuses retain the OPTIONAL native double and original database
// ordinal; runtime production sorting/rounded combat percentages are unrelated.
type RuntimeBuildingDefense struct {
	WallPolicy       *RuntimeBuildingWallPolicy `json:"wall_policy,omitempty"`
	Version          string                     `json:"version"`
	SourceIndex      int                        `json:"source_index"`
	DefendersPercent float64                    `json:"defenders_percent"`
}

// Government DefenseCoef is already an exact public double. This marker admits
// its native presence/version, avoiding a second contradictory coefficient.
type RuntimeGovernmentDefense struct {
	Version           string `json:"version"`
	WallPolicyVersion string `json:"wall_policy_version,omitempty"`
}

func validateBuildingDefense(profile *RuntimeBuildingDefense) error {
	if profile == nil {
		return nil
	}
	if err := validateBuildingWallPolicy(profile.WallPolicy); err != nil {
		return err
	}
	if profile.Version != OriginalCityDefenseVersion || profile.SourceIndex < 1 || profile.SourceIndex > 1<<20 || math.IsNaN(profile.DefendersPercent) || math.IsInf(profile.DefendersPercent, 0) {
		return fmt.Errorf("invalid native building defense profile")
	}
	return nil
}
func validateGovernmentDefense(government RuntimeGovernmentDefinition) error {
	if government.OriginalDefense == nil {
		return nil
	}
	if v := government.OriginalDefense.WallPolicyVersion; v != "" && v != CorrectedCityWallPolicyVersion {
		return fmt.Errorf("unsupported government city wall policy")
	}
	if government.OriginalDefense.Version != OriginalCityDefenseVersion || math.IsNaN(government.DefenseCoef) || math.IsInf(government.DefenseCoef, 0) {
		return fmt.Errorf("invalid native government defense profile")
	}
	return nil
}
func validateRuntimeCityDefense(production []RuntimeProduction, governments []RuntimeGovernmentDefinition) error {
	ordinals := make(map[int]bool)
	for _, item := range production {
		if err := validateBuildingDefense(item.OriginalDefense); err != nil {
			return err
		}
		if item.OriginalDefense != nil {
			if item.Kind != "building" || ordinals[item.OriginalDefense.SourceIndex] {
				return fmt.Errorf("native building defense kind/ordinal collision")
			}
			ordinals[item.OriginalDefense.SourceIndex] = true
		}
	}
	for _, government := range governments {
		if err := validateGovernmentDefense(government); err != nil {
			return err
		}
	}
	return nil
}

// OriginalCityDefenderBonus is buildingutil_GetDefendersBonus followed by
// CityData::GetDefendersBonus. The caller supplies ACTUAL effective buildings;
// no city/foreign world or AI-only rule exists here. Nil legacy profiles mean
// unavailable, not zero and not an inversion of rounded gameplay percentages.
func OriginalCityDefenderBonus(government RuntimeGovernmentDefinition, buildings []RuntimeProduction) (float64, bool, error) {
	if err := validateGovernmentDefense(government); err != nil {
		return 0, false, err
	}
	if len(buildings) > 1<<20 {
		return 0, false, fmt.Errorf("effective defense buildings exceed bound")
	}
	known := government.OriginalDefense != nil
	ordered := make([]RuntimeBuildingDefense, 0, len(buildings))
	ids := make(map[string]bool, len(buildings))
	ordinals := make(map[int]bool, len(buildings))
	for _, building := range buildings {
		if building.ID == "" || building.Kind != "building" || ids[building.ID] {
			return 0, false, fmt.Errorf("invalid/duplicate effective defense building")
		}
		ids[building.ID] = true
		if err := validateBuildingDefense(building.OriginalDefense); err != nil {
			return 0, false, err
		}
		if building.OriginalDefense == nil {
			known = false
			continue
		}
		if ordinals[building.OriginalDefense.SourceIndex] {
			return 0, false, fmt.Errorf("effective building defense ordinal collision")
		}
		ordinals[building.OriginalDefense.SourceIndex] = true
		ordered = append(ordered, *building.OriginalDefense)
	}
	if !known {
		return 0, false, nil
	}
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].SourceIndex < ordered[j].SourceIndex
	})
	bonus := float64(0)
	for _, building := range ordered {
		bonus += building.DefendersPercent
		if math.IsNaN(bonus) || math.IsInf(bonus, 0) {
			return 0, false, fmt.Errorf("native city building defense sum is nonfinite")
		}
	}
	bonus *= government.DefenseCoef
	if math.IsNaN(bonus) || math.IsInf(bonus, 0) {
		return 0, false, fmt.Errorf("native city government defense product is nonfinite")
	}
	return bonus, true, nil
}
