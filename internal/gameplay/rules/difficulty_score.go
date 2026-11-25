package rules

import (
	"fmt"
	"math"
	"strconv"
)

// DifficultyScoreFactors are the DiffDB factors as read by Score::GetPartialScoreValue
// for a game in progress. The source truncates these factors before multiplication.
type DifficultyScoreFactors struct {
	Feats              int32 `json:"feats"`
	Advances           int32 `json:"advances"`
	Wonders            int32 `json:"wonders"`
	Cities0To30        int32 `json:"cities_0_to_30"`
	Cities30To100      int32 `json:"cities_30_to_100"`
	Cities100To500     int32 `json:"cities_100_to_500"`
	Cities500Plus      int32 `json:"cities_500_plus"`
	CitiesRecaptured   int32 `json:"cities_recaptured"`
	Population         int32 `json:"population"`
	Rank               int32 `json:"rank"`
	OpponentsConquered int32 `json:"opponents_conquered"`
}

func (p *DifficultyScoreFactors) UnmarshalJSON(raw []byte) error {
	var next DifficultyScoreFactors
	if err := decodeRequiredRuntimeObject(raw, map[string]any{
		"feats": &next.Feats, "advances": &next.Advances, "wonders": &next.Wonders,
		"cities_0_to_30": &next.Cities0To30, "cities_30_to_100": &next.Cities30To100,
		"cities_100_to_500": &next.Cities100To500, "cities_500_plus": &next.Cities500Plus,
		"cities_recaptured": &next.CitiesRecaptured, "population": &next.Population,
		"rank": &next.Rank, "opponents_conquered": &next.OpponentsConquered,
	}, "difficulty score factors"); err != nil {
		return err
	}
	*p = next
	return nil
}

func parseDifficultyScoreFactors(fields []RetailRawField) (*DifficultyScoreFactors, error) {
	var next DifficultyScoreFactors
	targets := map[string]*int32{
		"FEATS_FACTOR": &next.Feats, "ADVANCES_FACTOR": &next.Advances, "WONDERS_FACTOR": &next.Wonders,
		"CITIES0TO30_FACTOR": &next.Cities0To30, "CITIES30TO100_FACTOR": &next.Cities30To100,
		"CITIES100TO500_FACTOR": &next.Cities100To500, "CITIES500PLUS_FACTOR": &next.Cities500Plus,
		"CITIES_RECAPTURED_FACTOR": &next.CitiesRecaptured, "POPULATION_FACTOR": &next.Population,
		"RANK_FACTOR": &next.Rank, "OPPONENTS_CONQUERED_FACTOR": &next.OpponentsConquered,
	}
	seen := 0
	for _, field := range fields {
		target, used := targets[field.Key]
		if !used {
			continue
		}
		if target == nil || len(field.Values) != 1 || len(field.Fields) != 0 {
			return nil, fmt.Errorf("difficulty requires one score factor %s", field.Key)
		}
		value, err := strconv.ParseFloat(field.Values[0], 64)
		value = math.Trunc(value)
		if err != nil || math.IsNaN(value) || value < math.MinInt32 || value > math.MaxInt32 {
			return nil, fmt.Errorf("difficulty score factor %s is out of range", field.Key)
		}
		*target = int32(value)
		targets[field.Key] = nil
		seen++
	}
	if seen == 0 {
		return nil, nil
	}
	if seen != len(targets) {
		return nil, fmt.Errorf("difficulty score factors are incomplete")
	}
	return &next, nil
}
