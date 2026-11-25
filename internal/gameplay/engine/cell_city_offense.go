package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type cellCityOffenseKey struct{ tileID, typeID string }

func cellCityOffenseSelected(runtime *rules.RuntimeRules) bool {
	if runtime == nil {
		return false
	}
	for _, b := range runtime.Production {
		if b.OriginalOffense != nil {
			return true
		}
	}
	return false
}

// Fresh actual built OR active owner wonder grants, not the obsolete-filtered
// economic effect list. Native worlds use their admitted source bit-mask getter;
// declared legacy worlds use their actual IDs without inventing native history.
func cellEffectiveCombatBuildings(state State, city City, runtime *rules.RuntimeRules) ([]rules.RuntimeProduction, error) {
	ids := map[string]bool{}
	if nativePipeline(runtime) || city.NativeEconomy != nil {
		mask, err := nativeSourceEffectiveBuildingMask(context.Background(), state, city.OwnerID, city.ID, runtime)
		if err != nil {
			return nil, err
		}
		for n, b := range runtime.NativeEconomy.Buildings {
			if mask&(uint64(1)<<uint(n)) != 0 {
				ids[b.ID] = true
			}
		}
	} else {
		for _, b := range city.Buildings {
			if ids[b.ID] {
				return nil, fmt.Errorf("duplicate actual city offense building")
			}
			ids[b.ID] = true
		}
		for _, wonder := range state.Wonders {
			if !wonderAppliesToPlayer(state, wonder, city.OwnerID) {
				continue
			}
			for _, effect := range wonder.Effects {
				if effect.Kind == EffectBuildingEverywhere && effect.ID != "" {
					ids[effect.ID] = true
				}
			}
		}
	}
	buildings := make([]rules.RuntimeProduction, 0, len(ids))
	for id := range ids {
		b, known := runtime.ProductionDefinition(id)
		if !known || b.Kind != ProductionBuilding {
			return nil, fmt.Errorf("effective city offense building not pinned")
		}
		buildings = append(buildings, b)
	}
	return buildings, nil
}

// One fresh table per bound trial/quote. Do not re-read whole source city/wonder
// state for every attacker/defender pair, and never retain this across callbacks.
func prepareCellCombatBuildings(state State, runtime *rules.RuntimeRules, sides ...[]*Unit) (map[string][]rules.RuntimeProduction, error) {
	result := map[string][]rules.RuntimeProduction{}
	seen := map[string]bool{}
	for _, units := range sides {
		for _, unit := range units {
			if seen[unit.TileID] {
				continue
			}
			seen[unit.TileID] = true
			city, known := cityByTile(state, unit.TileID)
			if !known {
				continue
			}
			buildings, err := cellEffectiveCombatBuildings(state, city, runtime)
			if err != nil {
				return nil, err
			}
			result[unit.TileID] = buildings
		}
	}
	return result, nil
}

// Called from both pair directions in the bound field. Source category tests
// refer to the DEFENDER movement mask, independent of the attacking unit type.
func cellSourceCityOffense(state State, runtime *rules.RuntimeRules, unit, target Unit, byTile map[string][]rules.RuntimeProduction, bonuses map[cellCityOffenseKey]float64) (float64, error) {
	base := float64(unit.Attack) + float64(combatModifierWithRuntime(state, runtime, unit, true))
	return cellSourceCityOffenseWithBase(runtime, unit, target, byTile, bonuses, base)
}
func cellSourceCityOffenseWithBase(runtime *rules.RuntimeRules, unit, target Unit, byTile map[string][]rules.RuntimeProduction, bonuses map[cellCityOffenseKey]float64, base float64) (float64, error) {
	buildings, known := byTile[unit.TileID]
	if !known {
		return base, nil
	}
	key := cellCityOffenseKey{tileID: unit.TileID, typeID: target.TypeID}
	if bonus, known := bonuses[key]; known {
		return base + bonus, nil
	}
	definition, known := runtime.Unit(target.TypeID)
	if !known || definition.Mobility == nil {
		return 0, fmt.Errorf("source city offense defender movement mask unavailable")
	}
	bonus, known, err := rules.CorrectedCityOffenseBonus(definition.Mobility, buildings)
	if err != nil {
		return 0, err
	}
	if !known {
		return 0, fmt.Errorf("source city offense coefficients unavailable")
	}
	bonuses[key] = bonus
	return base + bonus, nil
}
