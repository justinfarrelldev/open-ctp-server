package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Bind-local facts only. No callback/world/source admission capability escapes.
type cellSourcePairContext struct {
	positions      map[string]cellPositionFacts
	buildings      map[string][]rules.RuntimeProduction
	offenseBonuses map[cellCityOffenseKey]float64
	cityDefense    map[string]rules.CityDefenseComponents
}

func (c cellSourcePairContext) pair(state State, runtime *rules.RuntimeRules, attacker, defender Unit, aBase, dBase cellFieldStats) (cellCombatPair, error) {
	offense, err := cellSourceCityOffenseWithBase(runtime, attacker, defender, c.buildings, c.offenseBonuses, aBase.offense)
	if err != nil {
		return cellCombatPair{}, err
	}
	cityBonus := 0.0
	if components, known := c.cityDefense[defender.TileID]; known {
		cityBonus, err = cellSourceCityDefenseBonus(state, runtime, attacker, components)
		if err != nil {
			return cellCombatPair{}, err
		}
	} else if _, known := cityByTile(state, defender.TileID); known {
		return cellCombatPair{}, errCellCombatUnavailable
	}
	facts, known := c.positions[defender.TileID]
	if !known {
		return cellCombatPair{}, errCellCombatUnavailable
	}
	defense, err := cellSourcePositionDefenseWithBase(runtime, defender, cityBonus, facts, dBase.defense)
	if err != nil {
		return cellCombatPair{}, err
	}
	a, known := runtime.Unit(attacker.TypeID)
	if !known {
		return cellCombatPair{}, errCellCombatUnavailable
	}
	d, known := runtime.Unit(defender.TypeID)
	if !known {
		return cellCombatPair{}, errCellCombatUnavailable
	}
	mounted, known, err := rules.CorrectedMountedDefenseBonusWithBase(d, a, dBase.defense)
	if err != nil || !known {
		return cellCombatPair{}, errCellCombatUnavailable
	}
	air, known, err := rules.OriginalAirDefenseBonusWithBase(d, a, dBase.defense)
	if err != nil || !known {
		return cellCombatPair{}, errCellCombatUnavailable
	}
	defense += mounted + air
	// The separately validated closure proves CallMod's absent-segment branch,
	// not a guessed empty callback provider or a general SLIC implementation.
	if !finiteCellCombatValue(offense) || !finiteCellCombatValue(defense) {
		return cellCombatPair{}, errCellCombatUnavailable
	}
	offense, err = rules.SourceCombatModifierResult(offense, int32(offense))
	if err != nil {
		return cellCombatPair{}, err
	}
	defense, err = rules.SourceCombatModifierResult(defense, int32(defense))
	if err != nil {
		return cellCombatPair{}, err
	}
	return cellCombatPair{offense: offense, defense: defense}, nil
}
