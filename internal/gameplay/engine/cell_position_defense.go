package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

type cellPositionFacts struct {
	surface rules.NativeMovementMask
	terrain float64
	forts   []float64
}

func cellPositionDefenseSelected(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.PositionDefense != nil && runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion
}

// Current retained environment + actual DB-object subsequence. No terrain-domain
// reconstruction, completed-overlay snapshots, road flags or ID sorting.
func readCellPositionFacts(state State, runtime *rules.RuntimeRules, tile Tile) (cellPositionFacts, error) {
	var facts cellPositionFacts
	env, err := sourceCellEnvironmentPrepared(state, tile, runtime)
	if err != nil {
		return facts, err
	}
	terrain, known := runtime.Movement.Terrain(tile.Terrain)
	if !known || terrain.OriginalDefense == nil {
		return facts, errCellCombatUnavailable
	}
	objects, err := nativeCellDBObjectsPrepared(state, runtime, tile)
	if err != nil {
		return facts, err
	}
	facts.surface = env.Movement
	facts.terrain = terrain.OriginalDefense.Base
	for _, object := range objects {
		if object.Kind != NativeCellObjectDBImprovement {
			continue
		}
		effect, applicable, err := currentNativeImprovementEffect(runtime, object.ID, tile.Terrain)
		if err != nil {
			return cellPositionFacts{}, err
		}
		if applicable {
			facts.forts = append(facts.forts, effect.DefenseBonus)
		}
	}
	return facts, nil
}

func prepareCellPositionFacts(state State, runtime *rules.RuntimeRules, sides ...[]*Unit) (map[string]cellPositionFacts, error) {
	result := map[string]cellPositionFacts{}
	for _, units := range sides {
		for _, unit := range units {
			if _, known := result[unit.TileID]; known {
				continue
			}
			tile, known := tileByID(state, unit.TileID)
			if !known {
				return nil, errCellCombatUnavailable
			}
			facts, err := readCellPositionFacts(state, runtime, tile)
			if err != nil {
				return nil, err
			}
			result[unit.TileID] = facts
		}
	}
	return result, nil
}

func cellSourcePositionDefense(runtime *rules.RuntimeRules, unit Unit, cityBonus float64, facts cellPositionFacts) (float64, error) {
	definition, known := runtime.Unit(unit.TypeID)
	if !known || definition.Mobility == nil {
		return 0, errCellCombatUnavailable
	}
	if err := rules.ValidateRuntimeUnitMobility(definition.Mobility); err != nil {
		return 0, err
	}
	return rules.CorrectedPositionDefense(runtime.PositionDefense, rules.PositionDefenseInput{BaseDefense: float64(definition.Defense), DefenderMovement: definition.Mobility.Movement, Surface: facts.surface, CityBonus: cityBonus, Entrenched: unit.Fortified, TerrainBonus: facts.terrain, FortBonuses: facts.forts})
}
func cellSourcePositionDefenseWithBase(runtime *rules.RuntimeRules, unit Unit, cityBonus float64, facts cellPositionFacts, baseDefense float64) (float64, error) {
	definition, known := runtime.Unit(unit.TypeID)
	if !known || definition.Mobility == nil {
		return 0, errCellCombatUnavailable
	}
	if err := rules.ValidateRuntimeUnitMobility(definition.Mobility); err != nil {
		return 0, err
	}
	return rules.CorrectedPositionDefense(runtime.PositionDefense, rules.PositionDefenseInput{BaseDefense: baseDefense, DefenderMovement: definition.Mobility.Movement, Surface: facts.surface, CityBonus: cityBonus, Entrenched: unit.Fortified, TerrainBonus: facts.terrain, FortBonuses: facts.forts})
}
