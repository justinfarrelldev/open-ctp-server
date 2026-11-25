package rules

import (
	"fmt"
	"math"
	"strconv"
)

// DifficultyEffects contains executable DiffDB effects, separate from starting
// advance rolls. Nil preserves old pins without retroactively changing saves.
const sourceAIAdjustmentPolicy = "ctp2-diffdb-v1"

// ControllerNeutralDifficultyV1 is opt-in: old saves retain their captured
// controller-specific costs and grants. It excludes privilege, not difficulty
// effects which apply equally to every controller.
const ControllerNeutralDifficultyV1 = "ctp2-controller-neutral-v1"

type DifficultyEffects struct {
	ControllerPolicy      string                `json:"controller_policy,omitempty"`
	AIAdjustmentPolicy    string                `json:"ai_adjustment_policy,omitempty"`
	BaseScore             int                   `json:"base_score"`
	BigCityScale          float64               `json:"big_city_scale"`
	BigCityOffset         float64               `json:"big_city_offset"`
	AIStartingUnits       int                   `json:"ai_starting_units"`
	ExtraSettlerThreshold int                   `json:"extra_settler_threshold"`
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

	Score *DifficultyScoreFactors `json:"score,omitempty"`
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

// New imports retain DiffDB.cpp's unusual ahead-branch endpoint direction and
// float temporaries. Empty policy preserves the previously pinned server curve.
func (d DifficultyEffects) AIMultiplier(ratio float64, b DifficultyAIBand) float64 {
	if d.AIAdjustmentPolicy == sourceAIAdjustmentPolicy {
		return d.sourceAIMultiplier(ratio, b)
	}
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

func (d DifficultyEffects) sourceAIMultiplier(ratio float64, b DifficultyAIBand) float64 {
	rank := float64(float32(ratio))
	interpolate := func(minPercent, maxPercent, minValue, maxValue, origin float64) float64 {
		spread := float32(maxPercent - minPercent)
		values := float32(maxValue - minValue)
		fraction := float32((minPercent - rank) / math.Abs(float64(spread)))
		product := float32(values * fraction)
		return float64(float32(origin + float64(product)))
	}
	if rank < d.MinBehind {
		if rank < d.MaxBehind {
			return float64(float32(b.MaxBehind))
		}
		return interpolate(d.MinBehind, d.MaxBehind, b.MinBehind, b.MaxBehind, b.MinBehind)
	}
	if rank > d.MaxAhead {
		return float64(float32(b.MaxAhead))
	}
	if rank < d.MinAhead {
		return float64(float32(b.MinAhead))
	}
	return interpolate(d.MinAhead, d.MaxAhead, b.MinAhead, b.MaxAhead, b.MaxAhead)
}

func validateDifficultyEffects(d *DifficultyEffects) error {
	if d == nil {
		return nil
	}
	if d.ControllerPolicy != "" && d.ControllerPolicy != ControllerNeutralDifficultyV1 {
		return fmt.Errorf("unsupported difficulty controller policy")
	}
	if d.AIAdjustmentPolicy != "" && d.AIAdjustmentPolicy != sourceAIAdjustmentPolicy {
		return fmt.Errorf("unsupported difficulty AI adjustment policy")
	}
	if d.AIStartingUnits < 0 || d.AIStartingUnits > 11 || d.ExtraSettlerThreshold < 0 || d.BaseScore < 0 || d.ScienceHandicap < 0 || d.StartingGold < 0 || d.AIStartingGold < 0 || d.AIStartingPublicWorks < 0 || d.BaseContentment < 0 || d.RiotChance < 0 || d.HumanScienceBonus <= -1 || d.MaxBehind < 0 || d.MinBehind <= d.MaxBehind || d.MinAhead < d.MinBehind || d.MaxAhead <= d.MinAhead || d.Pollution.PopulationStart < 0 || d.Pollution.ProductionStart < 0 || d.Pollution.PopulationRatio < 0 || d.Pollution.ProductionRatio < 0 {
		return fmt.Errorf("difficulty effects contain invalid costs or interpolation bounds")
	}
	for _, bands := range [][]DifficultyAIBand{d.Technology, d.Production, d.Gold} {
		if len(bands) != 5 {
			return fmt.Errorf("difficulty effects require five AI age bands")
		}
		for _, band := range bands {
			for _, v := range []float64{band.MinBehind, band.MaxBehind, band.MinAhead, band.MaxAhead} {
				if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
					return fmt.Errorf("difficulty AI multipliers must be finite and positive")
				}
			}
		}
	}
	return nil
}

func cloneDifficultyEffects(d *DifficultyEffects) *DifficultyEffects {
	if d == nil {
		return nil
	}
	copy := *d
	if d.Score != nil {
		score := *d.Score
		copy.Score = &score
	}
	copy.Technology = append([]DifficultyAIBand(nil), d.Technology...)
	copy.Production = append([]DifficultyAIBand(nil), d.Production...)
	copy.Gold = append([]DifficultyAIBand(nil), d.Gold...)
	return &copy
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
	for _, key := range []string{"BASE_SCORE", "BIG_CITY_SCALE", "BIG_CITY_OFFSET", "AI_START_UNITS", "EXTRA_SETTLER_CHANCE", "BASE_CONTENTMENT", "SCIENCE_HANDICAP", "STARTING_GOLD", "AI_START_GOLD", "AI_START_PUBLIC_WORKS", "RIOT_CHANCE", "HUMAN_SCIENCE_BONUS", "HUMAN_FOOD_BONUS", "DISTANCE_FROM_CAPITOL_ADJUSTMENT", "AI_DISTANCE_FROM_CAPITOL_ADJUSTMENT", "POLLUTION_START_POPULATION_LEVEL", "POLLUTION_POPULATION_RATIO", "POLLUTION_START_PRODUCTION_LEVEL", "POLLUTION_PRODUCTION_RATIO", "AI_MIN_BEHIND_PERCENT", "AI_MAX_BEHIND_PERCENT", "AI_MIN_AHEAD_PERCENT", "AI_MAX_AHEAD_PERCENT"} {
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
	d := &DifficultyEffects{
		AIAdjustmentPolicy:    sourceAIAdjustmentPolicy,
		BaseScore:             int(scalar("BASE_SCORE")),
		BigCityScale:          scalar("BIG_CITY_SCALE"),
		BigCityOffset:         scalar("BIG_CITY_OFFSET"),
		AIStartingUnits:       int(scalar("AI_START_UNITS")),
		ExtraSettlerThreshold: int(scalar("EXTRA_SETTLER_CHANCE")),
		BaseContentment:       int(scalar("BASE_CONTENTMENT")),
		ScienceHandicap:       int(scalar("SCIENCE_HANDICAP")),
		StartingGold:          int(scalar("STARTING_GOLD")),
		AIStartingGold:        int(scalar("AI_START_GOLD")),
		AIStartingPublicWorks: int(scalar("AI_START_PUBLIC_WORKS")),
		RiotChance:            scalar("RIOT_CHANCE"),
		HumanScienceBonus:     scalar("HUMAN_SCIENCE_BONUS"),
		HumanFoodBonus:        scalar("HUMAN_FOOD_BONUS"),
		DistanceFromCapitol:   scalar("DISTANCE_FROM_CAPITOL_ADJUSTMENT"),
		AIDistanceFromCapitol: scalar("AI_DISTANCE_FROM_CAPITOL_ADJUSTMENT"),
		MinBehind:             scalar("AI_MIN_BEHIND_PERCENT"),
		MaxBehind:             scalar("AI_MAX_BEHIND_PERCENT"),
		MinAhead:              scalar("AI_MIN_AHEAD_PERCENT"),
		MaxAhead:              scalar("AI_MAX_AHEAD_PERCENT"),
		Pollution: RuntimePollutionModel{
			PopulationStart: int(scalar("POLLUTION_START_POPULATION_LEVEL")),
			PopulationRatio: int(scalar("POLLUTION_POPULATION_RATIO")),
			ProductionStart: int(scalar("POLLUTION_START_PRODUCTION_LEVEL")),
			ProductionRatio: int(scalar("POLLUTION_PRODUCTION_RATIO")),
		},
	}
	var err error
	if d.Score, err = parseDifficultyScoreFactors(fields); err != nil {
		return nil, err
	}
	if d.Technology, err = bands("TECHNOLOGY_COST"); err != nil {
		return nil, err
	}
	if d.Production, err = bands("PRODUCTION_COST_ADJUSTMENT"); err != nil {
		return nil, err
	}
	if d.Gold, err = bands("GOLD_ADJUSTMENT"); err != nil {
		return nil, err
	}
	if err := validateDifficultyEffects(d); err != nil {
		return nil, err
	}
	return d, nil
}
