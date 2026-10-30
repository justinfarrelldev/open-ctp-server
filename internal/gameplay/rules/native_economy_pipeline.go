package rules

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
)

// Additional full-pipeline source constants are a separate optional closed
// object: adding the pipeline never changes old core v1/v2 required fields.
type NativeEconomicPipelineConstants struct {
	BuildingProductionToValueModifier      float64 `json:"building_production_to_value_modifier"`
	BaseStarvationProtection               int     `json:"base_starvation_protection"`
	FoodToPollutionCoefficient             float64 `json:"food_to_pollution_coefficient"`
	DiscoveriesPollutionSizeModifier       float64 `json:"discoveries_pollution_size_modifier"`
	DiscoveriesPollutionProductionModifier float64 `json:"discoveries_pollution_production_modifier"`
	PopulationPollutionThreshold           int     `json:"population_pollution_threshold"`
	ProductionPollutionThreshold           int     `json:"production_pollution_threshold"`
	LocalPollutionLevel                    int     `json:"local_pollution_level"`
	LocalPollutionChance                   float64 `json:"local_pollution_chance"`
	AveragePollutionTurns                  int     `json:"average_pollution_turns"`
	PollutionForcesAnarchy                 int     `json:"pollution_forces_anarchy"`
}

func importNativePipelineConstants(directory string) (*NativeEconomicPipelineConstants, error) {
	raw, err := os.ReadFile(filepath.Join(directory, "Const.txt"))
	if err != nil {
		return nil, err
	}
	tokens, err := lexOriginalAI("Const.txt", raw)
	if err != nil {
		return nil, err
	}
	result := &NativeEconomicPipelineConstants{}
	ints := map[string]*int{"BASE_STARVATION_PROTECTION": &result.BaseStarvationProtection, "POPULATION_PRODUCES_POLLUTION_THRESHOLD": &result.PopulationPollutionThreshold, "PRODUCTION_PRODUCES_POLLUTION_THRESHOLD": &result.ProductionPollutionThreshold, "LOCAL_POLLUTION_LEVEL": &result.LocalPollutionLevel, "AVERAGE_POLLUTION_TURNS": &result.AveragePollutionTurns, "POLLUTION_FORCES_ANARCHY": &result.PollutionForcesAnarchy}
	floats := map[string]*float64{"BUILDING_PRODUCTION_TO_VALUE_MODIFIER": &result.BuildingProductionToValueModifier, "FOOD_TO_POLLUTION_COEF": &result.FoodToPollutionCoefficient, "DISCOVERIES_POLLUTION_SIZE_MODIFIER": &result.DiscoveriesPollutionSizeModifier, "DISCOVERIES_POLLUTION_PRODUCTION_MODIFIER": &result.DiscoveriesPollutionProductionModifier, "LOCAL_POLLUTION_CHANCE": &result.LocalPollutionChance}
	seen := map[string]bool{}
	for n, token := range tokens {
		integer, real := ints[token.value], floats[token.value]
		if integer == nil && real == nil {
			continue
		}
		if seen[token.value] || n+1 >= len(tokens) || tokens[n+1].line != token.line {
			return nil, fmt.Errorf("missing/duplicate pipeline constant %s", token.value)
		}
		seen[token.value] = true
		if integer != nil {
			v, e := strconv.ParseInt(tokens[n+1].value, 10, 32)
			if e != nil {
				return nil, e
			}
			*integer = int(v)
		} else {
			v, e := strconv.ParseFloat(tokens[n+1].value, 64)
			if e != nil {
				return nil, e
			}
			*real = v
		}
	}
	if len(seen) != len(ints)+len(floats) {
		return nil, fmt.Errorf("native pipeline constants incomplete")
	}
	return result, validateNativePipelineConstants(result)
}
func validateNativePipelineConstants(p *NativeEconomicPipelineConstants) error {
	if p == nil {
		return fmt.Errorf("native pipeline constants required")
	}
	v := reflect.ValueOf(*p)
	for n := 0; n < v.NumField(); n++ {
		field := v.Field(n)
		value := 0.0
		if field.Kind() == reflect.Int {
			value = float64(field.Int())
		} else {
			value = field.Float()
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1e6 {
			return fmt.Errorf("invalid native pipeline constant")
		}
	}
	if p.AveragePollutionTurns <= 0 || p.LocalPollutionChance > 1 {
		return fmt.Errorf("invalid native pipeline pollution window/chance")
	}
	return nil
}

type NativeEconomicPipelineGovernment struct {
	ConquestDistress     float64 `json:"conquest_distress"`
	ID                   string  `json:"id"`
	PollutionCoefficient float64 `json:"pollution_coefficient"`
}

func importNativePipelineGovernments(directory string) ([]NativeEconomicPipelineGovernment, error) {
	raw, err := os.ReadFile(filepath.Join(directory, "govern.txt"))
	if err != nil {
		return nil, err
	}
	records, err := ParseRetailRawRecords("govern.txt", raw, RetailCatalog{Kind: "government", Prefixes: []string{"GOVERNMENT_"}})
	if err != nil {
		return nil, err
	}
	result := []NativeEconomicPipelineGovernment{}
	for _, record := range records {
		values := record.Values("PollutionCoef")
		if len(values) != 1 {
			return nil, fmt.Errorf("missing raw pipeline PollutionCoef")
		}
		value, err := strconv.ParseFloat(values[0], 64)
		if err != nil {
			return nil, err
		}
		distress := record.Values("ConquestDistress")
		if len(distress) != 1 {
			return nil, fmt.Errorf("missing pipeline ConquestDistress")
		}
		rawDistress, err := strconv.ParseFloat(distress[0], 64)
		if err != nil {
			return nil, err
		}
		result = append(result, NativeEconomicPipelineGovernment{ID: record.ID, PollutionCoefficient: value, ConquestDistress: rawDistress})
	}
	return result, nil
}
