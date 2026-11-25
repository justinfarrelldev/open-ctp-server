package retail

import "context"

// SelectStrategicStates ports all released sstateevent.cpp handlers and their
// actual equal-priority hook order. It only selects named overlays; composition,
// identity-bound persistence, fact production and command authority are separate.
func SelectStrategicStates(ctx context.Context, input StrategicObservation) (StrategicSelection, error) {
	if err := validateStrategicObservation(ctx, input); err != nil {
		return StrategicSelection{}, err
	}
	result := StrategicSelection{Base: strategicBase(input.Personality), Incomplete: input.Incomplete}
	if input.Personality.Barbarian {
		result.Incomplete = false
		return result, nil
	}
	p := input.Personality
	add := func(name string, priority int64) {
		result.States = append(result.States, StrategicState{Strategy: name, Priority: priority})
	}
	// Equal GEV_PRI_Pre callbacks execute in reverse registration order; Init runs
	// last before Primary ComputeCurrentStrategy. Stable priority ties retain this.
	if input.MaximumThreat == nil {
		result.Incomplete = true
		if estimate := input.ThreatEstimate; estimate != nil {
			result.States = append(result.States, StrategicState{Strategy: strategicDefense(input.Round, *estimate, p), Priority: 800, Estimated: true})
		}
	} else {
		add(strategicDefense(input.Round, *input.MaximumThreat, p), 800)
	}
	switch {
	case p.ExplorationMinimal:
		add("STRATEGY_EXPLORE_NEAR", 1000)
	case p.ExplorationMedium:
		add("STRATEGY_EXPLORE_FAR", 1000)
	case p.ExplorationWide:
		add("STRATEGY_EXPLORE_WIDE", 1000)
	}
	if p.ExpansionMinimum || !p.ExpansionMaximum {
		add("STRATEGY_SETTLE_COMPACT", 1100)
	} else {
		add("STRATEGY_SETTLE_LARGE", 1100)
	}
	if input.AverageSettledContinentSize == nil {
		result.Incomplete = true
		if estimate := input.SettledContinentSizeEstimate; estimate != nil && *estimate > 0 && *estimate < 100 {
			result.States = append(result.States, StrategicState{Strategy: "STRATEGY_ISLAND_NATION", Priority: 150, Estimated: true})
		}
	} else if *input.AverageSettledContinentSize > 0 && *input.AverageSettledContinentSize < 100 {
		add("STRATEGY_ISLAND_NATION", 150)
	}
	if input.Round <= 75 {
		if p.ExpansionMaximum || p.ExplorationWide {
			add("STRATEGY_AGRESSIVE_START", 200)
		} else {
			add("STRATEGY_CAREFUL_START", 200)
		}
	}
	if (p.Military || p.Scientist) && p.Chaotic && p.Evil {
		add("STRATEGY_LAUNCH_NUKES", 150)
	}
	readiness, incomplete := strategicNuclearReadiness(input)
	result.Incomplete = result.Incomplete || incomplete
	if readiness != "" {
		result.States = append(result.States, StrategicState{Strategy: readiness, Priority: 100, Estimated: incomplete})
	}
	if input.AtWarCount > 0 {
		if eligible, known := strategicDemandConditions(true, input.Offense, input.Ranged, input.Defense); !known {
			result.Incomplete = true
		} else if eligible {
			add("STRATEGY_SEIGE", 200)
		}
		if eligible, known := strategicDemandConditions(false, input.Offense, input.Defense); !known {
			result.Incomplete = true
		} else if eligible {
			add("STRATEGY_DEFEND", 75)
		}
		if eligible, known := strategicDemandConditions(true, input.Offense, input.Defense); !known {
			result.Incomplete = true
		} else if eligible {
			if input.RecentWarIncursion == nil {
				result.Incomplete = true
			} else if *input.RecentWarIncursion {
				add("STRATEGY_ATTACK", 250)
			}
		}
	}
	sorted, err := PrioritizeStrategicStates(result.States)
	if err != nil {
		return StrategicSelection{}, err
	}
	result.States = sorted
	return result, nil
}
func strategicDemandConditions(atMost bool, demands ...*StrategicUnitDemand) (bool, bool) {
	known := true
	for _, demand := range demands {
		fraction, available := strategicUnbuilt(demand)
		if !available {
			known = false
			continue
		}
		if atMost && fraction > 0.5 || !atMost && fraction < 0.5 {
			return false, true
		}
	}
	return known, known
}
func strategicNuclearReadiness(input StrategicObservation) (string, bool) {
	if input.OwnNuclearCount == nil {
		return "", true
	}
	if *input.OwnNuclearCount == 0 {
		return "", false
	}
	maximum := int64(0)
	incomplete := false
	for _, opponent := range input.Opponents {
		if !opponent.Contact || opponent.Barbarian {
			continue
		}
		if opponent.NuclearCount == nil {
			incomplete = true
			continue
		}
		maximum = max(maximum, *opponent.NuclearCount)
		incomplete = incomplete || !opponent.Complete
	}
	switch {
	case maximum > 75 || maximum > 50 && input.Personality.Aggressive:
		return "STRATEGY_MAXIMUM_NUKES", incomplete
	case maximum > 50 || maximum > 25 && input.Personality.Aggressive:
		return "STRATEGY_AVERAGE_NUKES", incomplete
	case maximum > 25 || maximum > 10 && input.Personality.Aggressive:
		return "STRATEGY_MINIMAL_NUKES", incomplete
	default:
		return "", incomplete
	}
}
func strategicDefense(round, threat int64, p StrategicPersonality) string {
	level := 0
	if round < 75 {
		if threat > 10000 {
			level = 1
		}
	} else {
		switch {
		case threat > 50000:
			level = 4
		case threat > 25000:
			level = 3
		case threat > 10000:
			level = 2
		case threat > 5000:
			level = 1
		case threat > 1000:
			level = 0
		default:
			return "STRATEGY_DEFENSE_NONE"
		}
		if p.ExplorationMinimal && !p.Aggressive {
			level++
		}
	}
	return "STRATEGY_DEFENSE_" + []string{"NONE", "VERY_LOW", "LOW", "MEDIUM", "HIGH", "VERY_HIGH"}[level]
}
