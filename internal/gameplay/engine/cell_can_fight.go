package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Only current target resolution consumes this bind-local static rules view.
// World/cohort/visibility/actor/source/work/factory admission stays fresh outside.
func cellCanArmyFight(state State, runtime *rules.RuntimeRules, attackers, defenders []*Unit) bool {
	if runtime == nil || runtime.CellCanFightVersion == "" {
		return nativeCellFallbackCanArmyFight(state, attackers, defenders)
	}
	if runtime.CellCanFightVersion != rules.CellCanFightVersion || len(defenders) == 0 || len(attackers) > cellCombatWidth*cellCombatHeight || len(defenders) > cellCombatWidth*cellCombatHeight {
		return false
	}
	records := func(units []*Unit) ([]rules.RuntimeUnitDefinition, bool) {
		out := make([]rules.RuntimeUnitDefinition, 0, len(units))
		for _, u := range units {
			if u == nil {
				return nil, false
			}
			definition, known := runtime.Unit(u.TypeID)
			if !known {
				return nil, false
			}
			out = append(out, definition)
		}
		return out, true
	}
	a, known := records(attackers)
	if !known {
		return false
	}
	d, known := records(defenders)
	if !known {
		return false
	}
	_, city := cityByTile(state, defenders[0].TileID)
	water := false
	if !city {
		if runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
			return false
		}
		tile, known := tileByID(state, defenders[0].TileID)
		if !known {
			return false
		}
		environment, err := sourceCellEnvironmentPrepared(state, tile, runtime)
		if err != nil {
			return false
		}
		water = environment.Movement&(rules.NativeMoveSea|rules.NativeMoveShallowWater) != 0
	}
	can, known, err := rules.SourceArmyCanFight(a, d, city, water)
	return err == nil && known && can
}
