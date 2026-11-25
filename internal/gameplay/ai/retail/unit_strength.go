package retail

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// SourceUnitStrength is the per-contributor ArmyData::GetArmyStrength7779
// arithmetic: no-argument Unit getters are raw DB stats; HP is truncated before
// the products, and each complete product is truncated separately. Literal
// firepower0 is not1. The caller supplies actual owned HP and decides the source
// carrier substitution/agent count; this numerical kernel grants no authority.
// Reject unsafe/nonexact arithmetic rather than reproducing signed overflow.
func SourceUnitStrength(stats rules.RuntimeUnitTacticalClass, currentHP float64, shieldCost int) (Strength, error) {
	if err := rules.ValidateUnitTacticalClass(&stats); err != nil {
		return Strength{}, err
	}
	if math.IsNaN(currentHP) || math.IsInf(currentHP, 0) || currentHP <= 0 || currentHP > math.MaxInt32 || shieldCost < 0 || int64(shieldCost) > math.MaxInt32 {
		return Strength{}, fmt.Errorf("invalid source unit health/cost")
	}
	hp := math.Trunc(currentHP)
	product := func(stat float64) (float64, error) {
		value := stat * hp * stats.Firepower
		if math.IsNaN(value) || math.IsInf(value, 0) || value > float64(1<<53-1) {
			return 0, fmt.Errorf("source unit product exceeds exact safe strength range")
		}
		return math.Trunc(value), nil
	}
	attack, err := product(stats.Attack)
	if err != nil {
		return Strength{}, err
	}
	defense, err := product(stats.Defense)
	if err != nil {
		return Strength{}, err
	}
	ranged, err := product(stats.Ranged)
	if err != nil {
		return Strength{}, err
	}
	out := Strength{Attack: attack, Defense: defense, Ranged: ranged, Value: float64(shieldCost)}
	if stats.Defense > 0 {
		out.Defenders = 1
	}
	if stats.Ranged > 0 {
		out.RangedUnits = 1
	}
	return out, nil
}
