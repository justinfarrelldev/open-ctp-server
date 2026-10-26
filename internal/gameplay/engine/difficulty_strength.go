package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// DifficultyStrengths are the last yearly Strengths::Calculate measurements, not
// live assets that change AI prices after every move/build/research command.
type DifficultyStrengths struct {
	Knowledge  int `json:"knowledge"`
	Production int `json:"production"`
}

func computeDifficultyStrengths(state State, nation Nation, runtime *rules.RuntimeRules) DifficultyStrengths {
	result := DifficultyStrengths{}
	if runtime == nil {
		return result
	}
	for _, id := range nation.Advances {
		if advance, ok := runtime.Advance(id); ok {
			result.Knowledge += advance.Cost
		}
	}
	military := 0
	for _, unit := range state.Units {
		if unit.Attack <= 0 || nationForPlayer(state, unit.OwnerID) != nation.ID {
			continue
		}
		if item, ok := runtime.ProductionDefinition(unit.TypeID); ok {
			military += item.Cost
		}
	}
	result.Production = military / 2 // Player::GetMilitaryStrength, not total unit cost.
	for _, city := range state.Cities {
		if nationForPlayer(state, city.OwnerID) != nation.ID {
			continue
		}
		result.Production += city.Yields.Production
		for _, building := range city.Buildings {
			if item, ok := runtime.ProductionDefinition(building.ID); ok {
				result.Production += item.Cost
			}
		}
	}
	for _, wonder := range state.Wonders {
		if wonder.Destroyed || nationForPlayer(state, wonder.OwnerID) != nation.ID {
			continue
		}
		if item, ok := runtime.ProductionDefinition(wonder.ID); ok {
			result.Production += item.Cost
		}
	}
	return result
}

func recordDifficultyStrengths(state *State, runtime *rules.RuntimeRules) {
	if runtime == nil || runtime.DifficultyEffects() == nil || runtime.DifficultyEffects().AIAdjustmentPolicy == "" {
		return
	}
	for i := range state.Nations {
		snapshot := computeDifficultyStrengths(*state, state.Nations[i], runtime)
		state.Nations[i].DifficultyStrengths = &snapshot
	}
}
