package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func cellCityDefenseSelected(runtime *rules.RuntimeRules) bool {
	if runtime == nil {
		return false
	}
	for _, g := range runtime.Governments {
		if g.OriginalDefense != nil && g.OriginalDefense.WallPolicyVersion == rules.CorrectedCityWallPolicyVersion {
			return true
		}
	}
	return false
}

func prepareCellCityDefense(state State, runtime *rules.RuntimeRules, buildingsByTile map[string][]rules.RuntimeProduction) (map[string]rules.CityDefenseComponents, error) {
	result := make(map[string]rules.CityDefenseComponents, len(buildingsByTile))
	for tile, buildings := range buildingsByTile {
		city, known := cityByTile(state, tile)
		if !known {
			return nil, fmt.Errorf("current city defense disappeared")
		}
		nationID := nationForPlayer(state, city.OwnerID)
		governmentID := ""
		for _, n := range state.Nations {
			if n.ID == nationID {
				governmentID = n.GovernmentID
				break
			}
		}
		government, known := runtime.Government(governmentID)
		if !known {
			return nil, fmt.Errorf("source city government unavailable")
		}
		components, known, err := rules.CorrectedCityDefenseComponents(government, buildings)
		if err != nil {
			return nil, err
		}
		if !known {
			return nil, fmt.Errorf("source city defense components unavailable")
		}
		result[tile] = components
	}
	return result, nil
}

// Keep the separately scoped legacy non-city modifier contract until the complete
// native GetPositionDefense/GetDefense/SLIC profile replaces it. Do not subtract
// rounded city effects and re-add them or apply the old wall feature to totals.
func cellSourceCityDefense(state State, runtime *rules.RuntimeRules, unit, attacker Unit, byTile map[string]rules.CityDefenseComponents, parts combatDefenseParts) (float64, error) {
	parts.city = false
	base := float64(unit.Defense) + float64(combatDefenseModifierWithPolicies(state, runtime, unit, attacker, parts))
	components, known := byTile[unit.TileID]
	if !known {
		return base, nil
	}
	bonus, err := cellSourceCityDefenseBonus(state, runtime, attacker, components)
	if err != nil {
		return 0, err
	}
	return base + bonus, nil
}

func cellSourceCityDefenseBonus(state State, runtime *rules.RuntimeRules, attacker Unit, components rules.CityDefenseComponents) (float64, error) {
	definition, known := runtime.Unit(attacker.TypeID)
	if !known {
		return 0, fmt.Errorf("source wall attacker definition unavailable")
	}
	ignore := false
	for _, effect := range definition.Effects {
		if effect.Kind == EffectIgnoreCityWalls {
			ignore = true
			break
		}
	}
	rawReduction := ownerEffectSum(state, attacker.OwnerID, EffectReduceCityWalls)
	if rawReduction > 0 {
		return 0, fmt.Errorf("wall reduction feature has unsupported positive sign")
	}
	bonus, err := components.WithWallPolicy(ignore, -float64(rawReduction))
	if err != nil {
		return 0, err
	}
	return bonus, nil
}
