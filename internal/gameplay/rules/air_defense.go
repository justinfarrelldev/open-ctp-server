package rules

import (
	"fmt"
	"math"
)

const AirDefenseVersion = "ctp2-unit-air-defense-v1"

// UnitRecord::GetBonusAirDefense is a BOOL: GetDefense adds one database base
// defense for an attacking record with MovementTypeAir, not its lossy domain.
type RuntimeUnitAirDefense struct {
	Version string `json:"version"`
	Enabled bool   `json:"enabled"`
}

func (p *RuntimeUnitAirDefense) UnmarshalJSON(raw []byte) error {
	var next RuntimeUnitAirDefense
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "enabled": &next.Enabled}, "unit air defense"); err != nil {
		return err
	}
	if err := ValidateUnitAirDefense(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateUnitAirDefense(p *RuntimeUnitAirDefense) error {
	if p != nil && p.Version != AirDefenseVersion {
		return fmt.Errorf("unsupported source air-defense profile")
	}
	return nil
}

func OriginalAirDefenseBonus(defender, attacker RuntimeUnitDefinition) (float64, bool, error) {
	return OriginalAirDefenseBonusWithBase(defender, attacker, float64(defender.Defense))
}

func OriginalAirDefenseBonusWithBase(defender, attacker RuntimeUnitDefinition, baseDefense float64) (float64, bool, error) {
	if err := ValidateUnitAirDefense(defender.AirDefense); err != nil {
		return 0, false, err
	}
	if err := ValidateRuntimeUnitMobility(attacker.Mobility); err != nil {
		return 0, false, err
	}
	if defender.AirDefense == nil || attacker.Mobility == nil {
		return 0, false, nil
	}
	if baseDefense < 0 || math.IsNaN(baseDefense) || math.IsInf(baseDefense, 0) {
		return 0, false, fmt.Errorf("negative database base defense")
	}
	if !defender.AirDefense.Enabled || attacker.Mobility.Movement&NativeMoveAir == 0 {
		return 0, true, nil
	}
	return baseDefense, true, nil
}
