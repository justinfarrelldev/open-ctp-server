package rules

import (
	"fmt"
	"math"
	"strconv"
)

// CTP-COMBAT-012 excludes GetDefense's boolean-as-coefficient defect: use the
// pinned optional MountedBonus value, not bool BonusAgainstMounted (always1).
const MountedDefenseVersion = "ctp2-corrected-mounted-defense-v1"

type RuntimeMountedDefense struct {
	Version             string  `json:"version"`
	IsMounted           bool    `json:"is_mounted"`
	BonusAgainstMounted bool    `json:"bonus_against_mounted"`
	Coefficient         float64 `json:"coefficient"`
}

func (p *RuntimeMountedDefense) UnmarshalJSON(raw []byte) error {
	var next RuntimeMountedDefense
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "is_mounted": &next.IsMounted, "bonus_against_mounted": &next.BonusAgainstMounted, "coefficient": &next.Coefficient}, "mounted defense"); err != nil {
		return err
	}
	if err := ValidateMountedDefense(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateMountedDefense(p *RuntimeMountedDefense) error {
	if p != nil && (p.Version != MountedDefenseVersion || math.IsNaN(p.Coefficient) || math.IsInf(p.Coefficient, 0)) {
		return fmt.Errorf("invalid pinned mounted defense policy")
	}
	return nil
}
func projectMountedDefense(unit RetailUnit) *RuntimeMountedDefense {
	p := &RuntimeMountedDefense{Version: MountedDefenseVersion, IsMounted: retailContainsString(unit.Flags, "IsMounted"), BonusAgainstMounted: retailContainsString(unit.Flags, "BonusAgainstMounted")}
	fields := unit.FieldsByKey("MountedBonus")
	if len(fields) == 0 {
		if p.BonusAgainstMounted {
			return nil
		}
		return p
	}
	if len(fields) != 1 || len(fields[0].Values) != 1 || len(fields[0].Fields) != 0 {
		return nil
	}
	value, err := strconv.ParseFloat(fields[0].Values[0], 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	p.Coefficient = value
	return p
}

// Uses the DEFENDER's database base defense, not rounded percentages or health.
// The attacking unit's mounted trait is likewise pinned, not a mutable effect.
func CorrectedMountedDefenseBonus(defender, attacker RuntimeUnitDefinition) (float64, bool, error) {
	return CorrectedMountedDefenseBonusWithBase(defender, attacker, float64(defender.Defense))
}
func CorrectedMountedDefenseBonusWithBase(defender, attacker RuntimeUnitDefinition, baseDefense float64) (float64, bool, error) {
	if baseDefense < 0 || math.IsNaN(baseDefense) || math.IsInf(baseDefense, 0) {
		return 0, false, fmt.Errorf("invalid mounted defense base")
	}
	if err := ValidateMountedDefense(defender.MountedDefense); err != nil {
		return 0, false, err
	}
	if err := ValidateMountedDefense(attacker.MountedDefense); err != nil {
		return 0, false, err
	}
	if defender.MountedDefense == nil || attacker.MountedDefense == nil {
		return 0, false, nil
	}
	if !attacker.MountedDefense.IsMounted || !defender.MountedDefense.BonusAgainstMounted {
		return 0, true, nil
	}
	value := baseDefense * defender.MountedDefense.Coefficient
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false, fmt.Errorf("mounted defense product is nonfinite")
	}
	return value, true, nil
}
