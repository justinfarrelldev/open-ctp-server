package rules

import (
	"fmt"
	"math"
	"strconv"
)

const TacticalClassVersion = "ctp2-unit-tactical-class-v1"

type TacticalClass string

const (
	TacticalAir       TacticalClass = "air"
	TacticalNaval     TacticalClass = "naval"
	TacticalFlanker   TacticalClass = "flanker"
	TacticalGround    TacticalClass = "ground"
	TacticalNoncombat TacticalClass = "noncombat"
)

// The source constructor's ordered mask tests are not the materialized Domain
// or overrun eligibility. Flanker is an explicit DB flag, including known false.
type RuntimeUnitTacticalClass struct {
	Version   string  `json:"version"`
	Flanker   bool    `json:"flanker"`
	Attack    float64 `json:"attack"`
	Defense   float64 `json:"defense"`
	Ranged    float64 `json:"ranged"`
	Firepower float64 `json:"firepower"`
	Armor     float64 `json:"armor"`
}

func (p *RuntimeUnitTacticalClass) UnmarshalJSON(raw []byte) error {
	var next RuntimeUnitTacticalClass
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "flanker": &next.Flanker, "attack": &next.Attack, "defense": &next.Defense, "ranged": &next.Ranged, "firepower": &next.Firepower, "armor": &next.Armor}, "unit tactical class"); err != nil {
		return err
	}
	if err := ValidateUnitTacticalClass(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateUnitTacticalClass(p *RuntimeUnitTacticalClass) error {
	if p == nil {
		return nil
	}
	if p.Version != TacticalClassVersion {
		return fmt.Errorf("unsupported unit tactical class profile")
	}
	for _, value := range []float64{p.Attack, p.Defense, p.Ranged, p.Firepower, p.Armor} {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > math.MaxInt32 {
			return fmt.Errorf("invalid tactical database statistic")
		}
	}
	if math.Trunc(p.Ranged) != p.Ranged || math.Trunc(p.Firepower) != p.Firepower {
		return fmt.Errorf("noninteger source ranged/firepower statistic")
	}
	return nil
}

func projectOriginalTacticalClass(unit RetailUnit) *RuntimeUnitTacticalClass {
	// UnitRecord attack/defense are DOUBLE; the legacy materialized model's ints
	// cannot decide the strict .999 override. Malformed raw fields stay invalid,
	// never silently fall back to rounded mirrors or an absent legacy profile.
	stat := func(key string, fallback int) float64 {
		fields := unit.FieldsByKey(key)
		if len(fields) == 0 {
			return float64(fallback)
		}
		if len(fields) != 1 || len(fields[0].Values) != 1 || len(fields[0].Fields) != 0 {
			return math.NaN()
		}
		if key == "ZBRangeAttack" || key == "Firepower" {
			value, err := strconv.ParseInt(fields[0].Values[0], 10, 32)
			if err != nil {
				return math.NaN()
			}
			return float64(value)
		}
		value, err := strconv.ParseFloat(fields[0].Values[0], 64)
		if err != nil {
			return math.NaN()
		}
		return value
	}
	return &RuntimeUnitTacticalClass{Version: TacticalClassVersion, Flanker: retailContainsString(unit.Flags, "IsFlanker"), Attack: stat("Attack", unit.Attack), Defense: stat("Defense", unit.Defense), Ranged: stat("ZBRangeAttack", unit.ZBRangeAttack), Firepower: stat("Firepower", unit.Firepower), Armor: stat("Armor", unit.Armor)}
}

// OriginalTacticalClass implements the production CombatUnit constructor at
// CTP2Combat.cpp143–163, using pinned raw database statistics. Missing metadata is
// unknown, not a domain guess. The original leaves positive-stat unmatched masks
// uninitialized; reject those instead of reproducing undefined field behavior.
func OriginalTacticalClass(unit RuntimeUnitDefinition) (TacticalClass, bool, error) {
	if err := ValidateUnitTacticalClass(unit.TacticalClass); err != nil {
		return "", false, err
	}
	if unit.TacticalClass == nil {
		return "", false, nil
	}
	if err := ValidateRuntimeUnitMobility(unit.Mobility); err != nil {
		return "", false, err
	}
	if unit.Mobility == nil {
		return "", false, nil
	}
	// This strict override is independent of both movement type and overrun.
	if unit.TacticalClass.Attack < .999 && unit.TacticalClass.Defense < .999 && unit.TacticalClass.Ranged < .999 {
		return TacticalNoncombat, true, nil
	}
	movement := unit.Mobility.Movement
	switch {
	case movement == NativeMoveAir:
		return TacticalAir, true, nil
	case movement&(NativeMoveSea|NativeMoveShallowWater) != 0 && movement&^(NativeMoveSea|NativeMoveShallowWater) == 0:
		return TacticalNaval, true, nil
	case unit.TacticalClass.Flanker:
		return TacticalFlanker, true, nil
	case movement&(NativeMoveLand|NativeMoveMountain) != 0:
		return TacticalGround, true, nil
	}
	return "", false, fmt.Errorf("source movement mask has no initialized tactical class")
}
