package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

func cellAirDefenseSelected(runtime *rules.RuntimeRules) bool {
	if runtime == nil {
		return false
	}
	for _, unit := range runtime.Units {
		if unit.AirDefense != nil {
			return true
		}
	}
	return false
}
func cellAirDefenseBonus(runtime *rules.RuntimeRules, defender, attacker Unit) (float64, error) {
	d, known := runtime.Unit(defender.TypeID)
	if !known {
		return 0, errCellCombatUnavailable
	}
	a, known := runtime.Unit(attacker.TypeID)
	if !known {
		return 0, errCellCombatUnavailable
	}
	value, known, err := rules.OriginalAirDefenseBonus(d, a)
	if err != nil || !known {
		return 0, errCellCombatUnavailable
	}
	return value, nil
}
