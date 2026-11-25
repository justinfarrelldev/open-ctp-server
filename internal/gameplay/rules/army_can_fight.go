package rules

import (
	"fmt"
	"strings"
)

const CellCanFightVersion = "ctp2-cell-can-fight-v1"
const UnitCanFightVersion = "ctp2-unit-can-fight-v1"
const NativeAttackUnderwater uint32 = 1 << 7

type RuntimeUnitCanFight struct {
	Version   string `json:"version"`
	CanAttack uint32 `json:"can_attack"`
	Submarine bool   `json:"submarine"`
}

func (p *RuntimeUnitCanFight) UnmarshalJSON(raw []byte) error {
	var next RuntimeUnitCanFight
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "can_attack": &next.CanAttack, "submarine": &next.Submarine}, "unit CanFight"); err != nil {
		return err
	}
	if err := ValidateRuntimeUnitCanFight(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateRuntimeUnitCanFight(p *RuntimeUnitCanFight) error {
	if p != nil && (p.Version != UnitCanFightVersion || p.CanAttack & ^(uint32(allNativeMovement)|NativeAttackUnderwater) != 0) {
		return fmt.Errorf("unsupported unit CanFight version/bits")
	}
	return nil
}

func projectOriginalUnitCanFight(unit RetailUnit) *RuntimeUnitCanFight {
	p := &RuntimeUnitCanFight{Version: UnitCanFightVersion}
	for _, flag := range unit.Flags {
		p.Submarine = p.Submarine || strings.EqualFold(flag, "IsSubmarine")
	}
	fieldsByKey := func(key string) []RetailRawField {
		var result []RetailRawField
		for _, field := range unit.RawFields {
			if strings.EqualFold(field.Key, key) {
				result = append(result, field)
			}
		}
		return result
	}
	invalid := func() *RuntimeUnitCanFight { p.CanAttack = 1 << 31; return p }
	values := unit.CanAttack
	if fields := fieldsByKey("CanAttack"); len(fields) > 0 {
		values = nil
		// The released parser ORs each repeated CanAttack: Bit declaration.
		for _, field := range fields {
			if len(field.Fields) != 0 || len(field.Values) != 1 {
				return invalid()
			}
			values = append(values, field.Values...)
		}
	}
	for _, value := range values {
		switch strings.ToLower(value) {
		case "land":
			p.CanAttack |= uint32(NativeMoveLand)
		case "sea":
			p.CanAttack |= uint32(NativeMoveSea)
		case "air":
			p.CanAttack |= uint32(NativeMoveAir)
		case "mountain":
			p.CanAttack |= uint32(NativeMoveMountain)
		case "trade":
			p.CanAttack |= uint32(NativeMoveTrade)
		case "shallowwater":
			p.CanAttack |= uint32(NativeMoveShallowWater)
		case "space":
			p.CanAttack |= uint32(NativeMoveSpace)
		case "underwater":
			p.CanAttack |= NativeAttackUnderwater
		default:
			return invalid()
		}
	}
	for _, field := range fieldsByKey("IsSubmarine") {
		if len(field.Values) != 0 || len(field.Fields) != 0 {
			return invalid()
		}
		p.Submarine = true
	}
	return p
}

// SourceArmyCanFight is record-only; current physical cohort/city/water facts,
// actor/visibility/ownership/work/factory admission remain the caller's job.
func SourceArmyCanFight(attackers, defenders []RuntimeUnitDefinition, city, water bool) (bool, bool, error) {
	if len(attackers) == 0 || len(defenders) == 0 {
		return false, true, nil
	}
	positive, unknown := false, false
	for _, a := range attackers {
		if a.TacticalClass == nil {
			unknown = true
			continue
		}
		if err := ValidateUnitTacticalClass(a.TacticalClass); err != nil {
			return false, false, err
		}
		positive = positive || a.TacticalClass.Attack > 0
	}
	if !positive {
		return false, !unknown, nil
	}
	if city {
		return true, true, nil
	}
	unknown = false
	for _, a := range attackers {
		if err := ValidateRuntimeUnitCanFight(a.CanFight); err != nil {
			return false, false, err
		}
		for _, d := range defenders {
			if err := ValidateRuntimeUnitCanFight(d.CanFight); err != nil {
				return false, false, err
			}
			if err := ValidateRuntimeUnitMobility(d.Mobility); err != nil {
				return false, false, err
			}
			if a.CanFight == nil || d.CanFight == nil || d.Mobility == nil {
				unknown = true
				continue
			}
			if d.CanFight.Submarine && a.CanFight.CanAttack&NativeAttackUnderwater == 0 {
				continue
			}
			movement := d.Mobility.Movement
			if a.CanFight.CanAttack&uint32(movement) != 0 {
				return true, true, nil
			}
			if movement&NativeMoveSea == 0 && movement&NativeMoveAir == 0 && water && a.CanFight.CanAttack&uint32(NativeMoveSea|NativeMoveShallowWater) != 0 {
				return true, true, nil
			}
		}
	}
	return false, !unknown, nil
}
