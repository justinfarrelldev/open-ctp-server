package engine

import (
	"context"
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type cellAssaultBuilding struct {
	id          string
	sourceIndex int
}

// CityData::DestroyRandomBuilding walks actual BUILT bits in source DB order,
// not economic effective/granted buildings, canonical IDs or city slice order.
func cellAssaultBuildings(state State, tile string, runtime *rules.RuntimeRules) ([]cellAssaultBuilding, error) {
	if runtime == nil || runtime.CellCombatAftermath == nil {
		return nil, nil
	}
	if err := rules.ValidateCellCombatAftermath(runtime.CellCombatAftermath); err != nil {
		return nil, err
	}
	if runtime.CellCombatAftermath.AssaultDestroyBuildingChance == 0 {
		return nil, nil
	}
	city, exists := cityByTile(state, tile)
	if !exists {
		return nil, nil
	}
	seen := map[int]bool{}
	out := make([]cellAssaultBuilding, 0, len(city.Buildings))
	for _, building := range city.Buildings {
		definition, known := runtime.ProductionDefinition(building.ID)
		if !known || definition.Kind != ProductionBuilding || definition.OriginalDefense == nil || definition.OriginalDefense.SourceIndex < 1 || definition.OriginalDefense.SourceIndex > 64 {
			return nil, fmt.Errorf("source assault building index unavailable")
		}
		index := definition.OriginalDefense.SourceIndex
		if seen[index] {
			return nil, fmt.Errorf("ambiguous source assault building bit")
		}
		seen[index] = true
		capitol := false
		for _, effect := range definition.Effects {
			if effect.Kind == EffectCapitol {
				capitol = true
			}
		}
		if !capitol {
			out = append(out, cellAssaultBuilding{building.ID, index})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].sourceIndex < out[j].sourceIndex })
	return out, nil
}

func applyCellAssaultAftermath(ctx context.Context, state *State, actor, tile string, runtime *rules.RuntimeRules, sources Sources) error {
	if runtime == nil || runtime.CellCombatAftermath == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	candidates, err := cellAssaultBuildings(*state, tile, runtime)
	if err != nil {
		return err
	}
	value, exists := cityByTile(*state, tile)
	if !exists {
		return nil
	}
	city, _ := cityByID(*state, value.ID)
	p := runtime.CellCombatAftermath
	// Source assault comparisons intentionally do NOT truncate double thresholds.
	// Even chance0 and an empty built mask consume the city attempt draw.
	if float64(combatRoll(state, sources)%100) < p.AssaultDestroyBuildingChance*100 && len(candidates) > 0 {
		selected := candidates[combatRoll(state, sources)%uint64(len(candidates))]
		removed, err := removeBuildingByIDInState(state, city, selected.id)
		if err != nil {
			return err
		}
		if !removed {
			return fmt.Errorf("source assault building disappeared")
		}
		removeIllegalCityQueueItems(state, city, runtime)
	}
	if combatCellHasDefenders(*state, actor, tile) && city.Population > 1 && float64(combatRoll(state, sources)%100) < p.AssaultKillPopulationChance*100 {
		previous := city.Population
		city.Population--
		if city.NativeEconomy != nil {
			trimNativePopulationSpecialists(city)
		}
		recordAICityPopulation(state, *city, previous)
	}
	return ctx.Err()
}

// Aftermath's half-effective-HP victory predicate is distinct from the kernel's
// active/death cutoffs. Survival alone is not a victory/capture entitlement.
func cellCombatHasVictorySurvivor(state State, field *cellCombatField, scales map[string]float64) bool {
	for _, member := range field.members {
		if unit, exists := unitByID(state, member.id); exists && unitCurrentHealth(*unit)*scales[unit.ID] >= .5 {
			return true
		}
	}
	return false
}

func applyCellVeteranAftermath(ctx context.Context, state *State, attackers, defenders *cellCombatField, scales map[string]float64, attackerWon bool, runtime *rules.RuntimeRules, sources Sources) error {
	if runtime == nil || runtime.CellCombatAftermath == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	sourceBase := runtime.CellCanFightVersion != "" || runtime.PairBattleStatsVersion != ""
	if sourceBase && (runtime.CellCanFightVersion != "" && runtime.CellCanFightVersion != rules.CellCanFightVersion || runtime.PairBattleStatsVersion != "" && runtime.PairBattleStatsVersion != rules.PairBattleStatsVersion) {
		return errCellCombatUnavailable
	}
	var sourcePositive [2][cellCombatWidth * cellCombatHeight]bool
	// Resolve every selected static fact before any draw. No partial aftermath
	// trial is allowed to invent a missing DB base from an integer mirror.
	if sourceBase {
		for side, field := range []*cellCombatField{attackers, defenders} {
			if side == 0 && !attackerWon {
				continue
			}
			if len(field.members) > len(sourcePositive[side]) {
				return errCellCombatUnavailable
			}
			for n, member := range field.members {
				unit, exists := unitByID(*state, member.id)
				if !exists || side == 0 && unitCurrentHealth(*unit)*scales[unit.ID] < .5 {
					continue
				}
				definition, known := runtime.Unit(unit.TypeID)
				if !known || definition.TacticalClass == nil || rules.ValidateUnitTacticalClass(definition.TacticalClass) != nil {
					return errCellCombatUnavailable
				}
				sourcePositive[side][n] = definition.TacticalClass.Attack > 0
			}
		}
	}
	for side, field := range []*cellCombatField{attackers, defenders} {
		if side == 0 && !attackerWon {
			continue
		}
		for memberIndex, member := range field.members {
			if err := ctx.Err(); err != nil {
				return err
			}
			unit, exists := unitByID(*state, member.id)
			if !exists {
				continue
			}
			if side == 0 && unitCurrentHealth(*unit)*scales[unit.ID] < .5 {
				continue
			}
			// Already-veteran units still draw; zero-melee units do not. Unlike assault,
			// the release explicitly casts this promotion threshold to sint32.
			positive := unit.Attack > 0
			if sourceBase {
				positive = sourcePositive[side][memberIndex]
			}
			if positive && int(combatRoll(state, sources)%100) < int(runtime.CellCombatAftermath.CombatVeteranChance*100) {
				unit.Veteran = true
			}
			unit.Asleep = false
			if side == 0 {
				first := true
				unit.FirstMove = &first
			}
		}
	}
	return ctx.Err()
}
