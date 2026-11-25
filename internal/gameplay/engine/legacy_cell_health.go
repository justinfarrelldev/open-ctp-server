package engine

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Explicit compatibility admission, NOT a native birth/readiness/professional
// proof or a rule-pin upgrade. NativeHealth remains its separate sole authority.
const LegacyCellHealthVersion = "ctp2-legacy-cell-exact-health-v1"

type LegacyExactUnitHealth struct {
	Version string  `json:"version"`
	Current float64 `json:"current"`
}

func validLegacyExactHealth(hp *LegacyExactUnitHealth) bool {
	return hp != nil && hp.Version == LegacyCellHealthVersion && hp.Current >= 0 && hp.Current <= math.MaxInt32 && !math.IsNaN(hp.Current) && !math.IsInf(hp.Current, 0)
}
func (hp *LegacyExactUnitHealth) UnmarshalJSON(raw []byte) error {
	type plain LegacyExactUnitHealth
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return fmt.Errorf("invalid legacy exact HP: %w", err)
	}
	if !validLegacyExactHealth((*LegacyExactUnitHealth)(&next)) {
		return fmt.Errorf("invalid legacy exact HP version/value")
	}
	*hp = LegacyExactUnitHealth(next)
	return nil
}

// CurrentLegacyCellHealth validates the separate, explicitly admitted legacy
// authority, including its compatibility mirror. It never proves native history.
func CurrentLegacyCellHealth(unit Unit) (float64, error) {
	if !validLegacyUnitHealth(unit) {
		return 0, fmt.Errorf("invalid legacy exact HP authority")
	}
	return unit.ExactHealth.Current, nil
}

func cloneLegacyExactHealth(hp *LegacyExactUnitHealth) *LegacyExactUnitHealth {
	if hp == nil {
		return nil
	}
	next := *hp
	return &next
}
func setLegacyExactHealth(unit *Unit, current float64) error {
	if unit == nil || unit.NativeHealth != nil || !validLegacyExactHealth(unit.ExactHealth) {
		return fmt.Errorf("legacy exact HP authority unavailable")
	}
	next := *unit.ExactHealth
	next.Current = current
	if !validLegacyExactHealth(&next) || unit.MaxHealth <= 0 || unit.MaxHealth > math.MaxInt32 || current > float64(unit.MaxHealth) {
		return fmt.Errorf("invalid legacy exact HP transition")
	}
	unit.ExactHealth = &next
	unit.Health = int(math.Ceil(current))
	return nil
}
func validLegacyUnitHealth(unit Unit) bool {
	return validLegacyExactHealth(unit.ExactHealth) && unit.NativeHealth == nil && unit.MaxHealth > 0 && unit.MaxHealth <= math.MaxInt32 && unit.ExactHealth.Current <= float64(unit.MaxHealth) && unit.Health == int(math.Ceil(unit.ExactHealth.Current))
}

// Preflight every unit before publishing ANY transition. The eventual explicit
// cell-admission command supplies version under the aggregate lock/CAS and records
// its policy in the command event. Merely loading an old save never calls this.
func validateLegacyCellHealthAdmission(state *State, version string) error {
	if state == nil || version != LegacyCellHealthVersion {
		return fmt.Errorf("unsupported legacy exact HP admission")
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if state.NativeSourcePreflight || state.NativeSourceTurn != nil || state.NativeArmyRoster != nil || runtime != nil && (runtime.NativeUnitHealthVersion != "" || runtime.NativeArmyRosterVersion != "" || runtime.NativePhysicalOrderVersion != "") {
		return fmt.Errorf("native health/history cannot be repaired by legacy admission")
	}
	for _, unit := range state.Units {
		if unit.NativeHealth != nil {
			return fmt.Errorf("native HP cannot be rewritten by legacy admission")
		}
		if unit.ExactHealth != nil {
			if !validLegacyUnitHealth(unit) {
				return fmt.Errorf("invalid admitted legacy HP")
			}
			continue
		}
		if unit.Health < 0 || unit.MaxHealth <= 0 || unit.Health > unit.MaxHealth || unit.MaxHealth > math.MaxInt32 {
			return fmt.Errorf("legacy HP admission requires valid current/max health")
		}
	}
	return nil
}

func admitLegacyCellHealth(state *State, version string) error {
	if err := validateLegacyCellHealthAdmission(state, version); err != nil {
		return err
	}
	for n := range state.Units {
		unit := &state.Units[n]
		if unit.ExactHealth == nil {
			unit.ExactHealth = &LegacyExactUnitHealth{Version: version, Current: float64(unit.Health)}
		}
	}
	return nil
}

// Existing ordinary attacks share the authority dispatch without changing old
// integer games or the native damage/readiness path. Cell-v1 firepower/armor
// damage is resolved privately and committed separately as exact base HP.
func applyOrdinaryCombatDamage(state State, target *Unit, damage int, runtime *rules.RuntimeRules, adjustReadiness bool) error {
	if target == nil {
		return fmt.Errorf("combat damage requires target")
	}
	if target.NativeHealth != nil {
		return applyNativeUnitDamage(state, target, float64(damage), runtime)
	}
	if target.ExactHealth != nil {
		if damage < 0 {
			return fmt.Errorf("invalid exact combat damage")
		}
		exact := float64(damage)
		if adjustReadiness {
			exact *= 100 / float64(readinessHPModifierCentis(state, target.OwnerID))
		}
		return setLegacyExactHealth(target, max(0, unitCurrentHealth(*target)-exact))
	}
	if adjustReadiness {
		damage = readinessAdjustedCombatDamage(state, *target, damage)
	}
	target.Health -= damage
	return nil
}

// Assert the marshaled codec remains field-closed even if its Go type grows.
var _ json.Unmarshaler = (*LegacyExactUnitHealth)(nil)
