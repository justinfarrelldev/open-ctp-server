package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

func nationIsAI(state State, nationID string) bool {
	found := false
	for _, p := range state.Players {
		if p.NationID == nationID {
			found = true
			if p.Controller != ControllerAI {
				return false
			}
		}
	}
	return found
}

func researchCost(state State, nation Nation, advance rules.RuntimeAdvanceDefinition, runtime *rules.RuntimeRules) int {
	if runtime == nil || runtime.DifficultyEffects() == nil {
		return advance.Cost
	}
	d := runtime.DifficultyEffects()
	cost := advance.Cost + d.ScienceHandicap*len(nation.Advances)
	if d.ControllerPolicy == rules.ControllerNeutralDifficultyV1 {
		return max(1, cost)
	}
	if nationIsAI(state, nation.ID) {
		cost = int(math.Ceil(float64(cost) * difficultyAIMultiplier(state, nation, runtime, "technology")))
	} else {
		cost += int(math.Ceil(float64(cost) * d.HumanScienceBonus))
	}
	return max(1, cost)
}

// The original executable uses age 0 at all three adjustment call sites
// (Advances.cpp, bldque.cpp, Player.cpp), despite DiffDB carrying five ages.
func difficultyAIMultiplier(state State, nation Nation, runtime *rules.RuntimeRules, kind string) float64 {
	if runtime == nil || runtime.DifficultyEffects() == nil || !nationIsAI(state, nation.ID) {
		return 1
	}
	d := runtime.DifficultyEffects()
	// Return BEFORE any foreign-strength read: neutral costs must not depend
	// on hidden opponents, even when the actor happens to be an AI.
	if d.ControllerPolicy == rules.ControllerNeutralDifficultyV1 {
		return 1
	}
	bands := d.Technology
	if kind == "production" {
		bands = d.Production
	} else if kind == "gold" {
		bands = d.Gold
	}
	if len(bands) == 0 {
		return 1
	}
	value := difficultyStrength(state, nation, kind)
	low, high := math.Inf(1), 0.0
	for _, other := range state.Nations {
		if nationIsAI(state, other.ID) {
			continue
		}
		strength := difficultyStrength(state, other, kind)
		low = math.Min(low, strength)
		high = math.Max(high, strength)
	}
	ratio := 1.0
	if value < low && low > 0 && !math.IsInf(low, 1) {
		ratio = value / low
	} else if value > high && high > 0 {
		ratio = value / high
	}
	return d.AIMultiplier(ratio, bands[0])
}

func difficultyStrength(state State, nation Nation, kind string) float64 {
	if kind == "technology" || kind == "production" {
		runtime, _ := runtimeRulesForState(state)
		if runtime != nil && runtime.DifficultyEffects() != nil && runtime.DifficultyEffects().AIAdjustmentPolicy != "" {
			snapshot := nation.DifficultyStrengths
			if snapshot == nil {
				current := computeDifficultyStrengths(state, nation, runtime)
				snapshot = &current
			}
			if kind == "technology" {
				return float64(snapshot.Knowledge)
			}
			return float64(snapshot.Production)
		}
	}
	if kind == "technology" {
		runtime, _ := runtimeRulesForState(state)
		total := 0
		for _, id := range nation.Advances {
			if runtime != nil {
				if a, ok := runtime.Advance(id); ok {
					total += a.Cost
				}
			}
		}
		return float64(total)
	}
	if kind == "gold" && nation.GoldIncomeStrength != nil {
		return float64(*nation.GoldIncomeStrength)
	}
	total := 0
	for _, city := range state.Cities {
		if nationForPlayer(state, city.OwnerID) == nation.ID {
			if kind == "gold" {
				percent := nationSciencePercent(nation, maxSciencePercentForNation(nation))
				total += city.Yields.Gold - city.Yields.Gold*percent/100
			} else {
				total += city.Yields.Production
			}
		}
	}
	return float64(total)
}

func difficultyProductionCost(state State, ownerID string, item ProductionItem, runtime *rules.RuntimeRules) int {
	if runtime != nil && runtime.DifficultyEffects() != nil && runtime.DifficultyEffects().ControllerPolicy == rules.ControllerNeutralDifficultyV1 {
		return item.Cost
	}
	if item.Kind != ProductionUnit && item.Kind != ProductionBuilding {
		return item.Cost
	}
	nation := nationForID(&state, nationForPlayer(state, ownerID))
	if nation == nil {
		return item.Cost
	}
	return max(1, int(math.Ceil(float64(item.Cost)*difficultyAIMultiplier(state, *nation, runtime, "production"))))
}

func stateDifficulty(state State) *rules.DifficultyEffects {
	runtime, err := runtimeRulesForState(state)
	if err != nil || runtime == nil {
		return nil
	}
	return runtime.DifficultyEffects()
}
