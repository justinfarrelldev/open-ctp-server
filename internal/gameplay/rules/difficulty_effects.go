package rules

import (
	"fmt"
	"math"
	"strconv"
)

// DifficultyEffects contains executable DiffDB effects, separate from starting
// advance rolls. Nil preserves old pins without retroactively changing saves.
type DifficultyEffects struct {
	BaseContentment       int                   `json:"base_contentment"`
	ScienceHandicap       int                   `json:"science_handicap"`
	StartingGold          int                   `json:"starting_gold"`
	AIStartingGold        int                   `json:"ai_starting_gold"`
	AIStartingPublicWorks int                   `json:"ai_starting_public_works"`
	RiotChance            float64               `json:"riot_chance"`
	HumanScienceBonus     float64               `json:"human_science_bonus"`
	HumanFoodBonus        float64               `json:"human_food_bonus"`
	DistanceFromCapitol   float64               `json:"distance_from_capitol"`
	AIDistanceFromCapitol float64               `json:"ai_distance_from_capitol"`
	Pollution             RuntimePollutionModel `json:"pollution"`
	MinBehind             float64               `json:"min_behind"`
	MaxBehind             float64               `json:"max_behind"`
	MinAhead              float64               `json:"min_ahead"`
	MaxAhead              float64               `json:"max_ahead"`
	Technology            []DifficultyAIBand    `json:"technology"`
	Production            []DifficultyAIBand    `json:"production"`
	Gold                  []DifficultyAIBand    `json:"gold"`
}

type DifficultyAIBand struct {
	MinBehind float64 `json:"min_behind"`
	MaxBehind float64 `json:"max_behind"`
	MinAhead  float64 `json:"min_ahead"`
	MaxAhead  float64 `json:"max_ahead"`
}

func (r RuntimeRules) DifficultyEffects() *DifficultyEffects {
	if r.StartingAdvances == nil {
		return nil
	}
	p, ok := r.StartingAdvances.Difficulty()
	if !ok {
		return nil
	}
	return p.Effects
}

// Correct the original ahead-branch extrapolation in DiffDB.cpp: interpolate
// between endpoints, never create negative costs/income or a discontinuity.
func (d DifficultyEffects) AIMultiplier(ratio float64, b DifficultyAIBand) float64 {
	if ratio < d.MinBehind {
		if ratio <= d.MaxBehind || d.MinBehind <= d.MaxBehind {
			return b.MaxBehind
		}
		return b.MinBehind + (b.MaxBehind-b.MinBehind)*(d.MinBehind-ratio)/(d.MinBehind-d.MaxBehind)
	}
	if ratio <= d.MinAhead {
		return b.MinAhead
	}
	if ratio >= d.MaxAhead || d.MaxAhead <= d.MinAhead {
		return b.MaxAhead
	}
	return b.MinAhead + (b.MaxAhead-b.MinAhead)*(ratio-d.MinAhead)/(d.MaxAhead-d.MinAhead)
}

func parseDifficultyEffects(fields []RetailRawField) (*DifficultyEffects, error) {
	found := false
	for _, f := range fields {
		found = found || f.Key == "BASE_CONTENTMENT"
	}
	if !found {
		return nil, nil
	} // legacy, minimal starting-advance-only fixtures
	values := map[string][]float64{}
	for _, f := range fields {
		if len(f.Fields) > 0 {
			continue
		}
		for _, s := range f.Values {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				break
			} // TIME_SCALE labels, advance identifiers, etc.
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("difficulty %s is not finite", f.Key)
			}
			values[f.Key] = append(values[f.Key], v)
		}
	}
	scalar := func(key string) float64 {
		v := values[key]
		if len(v) == 0 {
			return 0
		}
		return v[0]
	}
	for _, key := range []string{"BASE_CONTENTMENT", "SCIENCE_HANDICAP", "STARTING_GOLD", "AI_START_GOLD", "RIOT_CHANCE", "HUMAN_SCIENCE_BONUS", "AI_MIN_BEHIND_PERCENT", "AI_MAX_BEHIND_PERCENT", "AI_MIN_AHEAD_PERCENT", "AI_MAX_AHEAD_PERCENT"} {
		if len(values[key]) != 1 {
			return nil, fmt.Errorf("difficulty requires scalar %s", key)
		}
	}
	bands := func(suffix string) ([]DifficultyAIBand, error) {
		keys := []string{"AI_MIN_BEHIND_" + suffix, "AI_MAX_BEHIND_" + suffix, "AI_MIN_AHEAD_" + suffix, "AI_MAX_AHEAD_" + suffix}
		for _, key := range keys {
			if len(values[key]) != 5 {
				return nil, fmt.Errorf("difficulty requires five age values for %s", key)
			}
		}
		result := make([]DifficultyAIBand, 5)
		for i := range result {
			result[i] = DifficultyAIBand{values[keys[0]][i], values[keys[1]][i], values[keys[2]][i], values[keys[3]][i]}
		}
		return result, nil
	}
	d := &DifficultyEffects{BaseContentment: int(scalar("BASE_CONTENTMENT")), ScienceHandicap: int(scalar("SCIENCE_HANDICAP")), StartingGold: int(scalar("STARTING_GOLD")), AIStartingGold: int(scalar("AI_START_GOLD")), AIStartingPublicWorks: int(scalar("AI_START_PUBLIC_WORKS")), RiotChance: scalar("RIOT_CHANCE"), HumanScienceBonus: scalar("HUMAN_SCIENCE_BONUS"), HumanFoodBonus: scalar("HUMAN_FOOD_BONUS"), DistanceFromCapitol: scalar("DISTANCE_FROM_CAPITOL_ADJUSTMENT"), AIDistanceFromCapitol: scalar("AI_DISTANCE_FROM_CAPITOL_ADJUSTMENT"), MinBehind: scalar("AI_MIN_BEHIND_PERCENT"), MaxBehind: scalar("AI_MAX_BEHIND_PERCENT"), MinAhead: scalar("AI_MIN_AHEAD_PERCENT"), MaxAhead: scalar("AI_MAX_AHEAD_PERCENT"), Pollution: RuntimePollutionModel{PopulationStart: int(scalar("POLLUTION_START_POPULATION_LEVEL")), PopulationRatio: int(scalar("POLLUTION_POPULATION_RATIO")), ProductionStart: int(scalar("POLLUTION_START_PRODUCTION_LEVEL")), ProductionRatio: int(scalar("POLLUTION_PRODUCTION_RATIO"))}}
	var err error
	if d.Technology, err = bands("TECHNOLOGY_COST"); err != nil {
		return nil, err
	}
	if d.Production, err = bands("PRODUCTION_COST_ADJUSTMENT"); err != nil {
		return nil, err
	}
	if d.Gold, err = bands("GOLD_ADJUSTMENT"); err != nil {
		return nil, err
	}
	return d, nil
}
