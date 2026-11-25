package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// Original pop.cdb's five '= 0' constructor defaults are materialized by the
// zero-valued typed record; the shared schema lexer has no '=' production.
const nativePopSchema = `Pop { Record Advance EnableAdvance Int Science Int Happiness Int Food Int Production Int Commerce }`
const nativeSizeSchema = `CitySize { Int Population Int SquaredRadius Int IntRadius Float VisionRadius Int MaxWorkers Int GrowthRate Int MinGrowthRate Int MaxSurplusFood Int BaseOvercrowding Int BaseMaxPop }`

func parseNativeEconomyRecords(name string, data []byte, schemaText string) ([]RetailRawRecord, error) {
	if len(data) > 4<<20 {
		return nil, fmt.Errorf("native economic source too large")
	}
	schemaTokens, err := lexOriginalAI("native-economy.cdb", []byte(schemaText))
	if err != nil {
		return nil, err
	}
	sp := aiTokenParser{file: "native-economy.cdb", tokens: schemaTokens}
	kind, err := sp.identifier()
	if err != nil {
		return nil, err
	}
	if err = sp.expect("{"); err != nil {
		return nil, err
	}
	fields, err := sp.schemaFields(map[string][]aiSchemaField{})
	if err != nil {
		return nil, err
	}
	tokens, err := lexOriginalAI(name, data)
	if err != nil {
		return nil, err
	}
	p := aiTokenParser{file: name, tokens: tokens}
	count, err := p.recordCount()
	if err != nil {
		return nil, err
	}
	result := []RetailRawRecord{}
	ids := map[string]bool{}
	for !p.done() {
		if len(result) >= 65536 {
			return nil, fmt.Errorf("native economic record limit")
		}
		id, err := p.identifier()
		if err != nil {
			return nil, err
		}
		if ids[id] {
			return nil, fmt.Errorf("duplicate native economic record")
		}
		ids[id] = true
		if err = p.expect("{"); err != nil {
			return nil, err
		}
		values, err := p.dataFields(fields)
		if err != nil {
			return nil, err
		}
		result = append(result, RetailRawRecord{Kind: kind, ID: id, Fields: values})
	}
	if count >= 0 && count != len(result) {
		return nil, fmt.Errorf("native economic record count mismatch")
	}
	return result, nil
}

// ImportNativeEconomy is deliberately explicit. Legacy retail import does not
// read/activate these tables, assert absent mod callbacks or migrate old pins.
// The caller opts into the supported DEFAULT city-happiness callback contract.
// Source record order, zero defaults and the complete referenced runtime cohort
// survive canonical ID sorting; unknown active effects are rejected by mechanics.
func ImportNativeEconomy(directory string, runtime RuntimeRules) (*RuntimeNativeEconomy, error) {
	return importNativeEconomy(directory, runtime, NativeEconomyVersion)
}

// ImportNativeEconomicPipeline explicitly selects the complete source pipeline
// contract. Admission is not an assertion that every execution callback exists.
func ImportNativeEconomicPipeline(directory string, runtime RuntimeRules) (*RuntimeNativeEconomy, error) {
	p, err := ImportNativeEconomyV2(directory, runtime)
	if err != nil {
		return nil, err
	}
	p.PipelineConstants, err = importNativePipelineConstants(directory)
	if err != nil {
		return nil, err
	}
	p.PipelineGovernments, err = importNativePipelineGovernments(directory)
	if err != nil {
		return nil, err
	}
	p.WorldEcology, err = importNativeWorldEcology(directory)
	if err != nil {
		return nil, err
	}
	p.Infection, err = importNativeEconomicInfection(directory)
	if err != nil {
		return nil, err
	}
	p.PipelineVersion = NativeEconomicPipelineV1
	return p, nil
}

// ImportNativeEconomyV2 opts into required source player histories. It does not
// upgrade v1 pins or initialize existing players; actual fresh-player creation
// must explicitly construct the v2 canonical player cache.
func ImportNativeEconomyV2(directory string, runtime RuntimeRules) (*RuntimeNativeEconomy, error) {
	return importNativeEconomy(directory, runtime, NativeEconomyVersionV2)
}

func importNativeEconomy(directory string, runtime RuntimeRules, version string) (*RuntimeNativeEconomy, error) {
	read := func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(directory, name)) }
	raw, err := read("Pop.txt")
	if err != nil {
		return nil, err
	}
	pops, err := parseNativeEconomyRecords("Pop.txt", raw, nativePopSchema)
	if err != nil {
		return nil, err
	}
	raw, err = read("citysize0.txt")
	if err != nil {
		return nil, err
	}
	sizes, err := parseNativeEconomyRecords("citysize0.txt", raw, nativeSizeSchema)
	if err != nil {
		return nil, err
	}
	p := &RuntimeNativeEconomy{Version: version, Geometry: NativeEconomyGeometry, ModPolicy: NativeEconomyDefaultMod, Pops: []NativeEconomyPop{}, Sizes: []NativeEconomyCitySize{}, Governments: []NativeEconomyGovernment{}, Buildings: []NativeEconomyAsset{}, Wonders: []NativeEconomyAsset{}}
	for _, record := range pops {
		out := NativeEconomyPop{ID: record.ID, EnableAdvance: record.FirstValue("EnableAdvance")}
		targets := map[string]*int{"Science": &out.Science, "Happiness": &out.Happiness, "Food": &out.Food, "Production": &out.Production, "Commerce": &out.Commerce}
		for _, field := range record.Fields {
			if target := targets[field.Key]; target != nil {
				value, err := strconv.ParseInt(field.Values[0], 10, 32)
				if err != nil {
					return nil, err
				}
				*target = int(value)
			}
		}
		p.Pops = append(p.Pops, out)
	}
	for _, record := range sizes {
		out := NativeEconomyCitySize{ID: record.ID}
		targets := map[string]*int{"Population": &out.Population, "SquaredRadius": &out.SquaredRadius, "IntRadius": &out.IntRadius, "MaxWorkers": &out.MaxWorkers, "GrowthRate": &out.GrowthRate, "MinGrowthRate": &out.MinGrowthRate, "MaxSurplusFood": &out.MaxSurplusFood, "BaseOvercrowding": &out.BaseOvercrowding, "BaseMaxPop": &out.BaseMaxPop}
		if len(record.Fields) != len(targets)+1 {
			return nil, fmt.Errorf("native city-size fields missing")
		}
		for _, field := range record.Fields {
			if target := targets[field.Key]; target != nil {
				value, err := strconv.ParseInt(field.Values[0], 10, 32)
				if err != nil {
					return nil, err
				}
				*target = int(value)
			} else if field.Key == "VisionRadius" {
				out.VisionRadius, err = strconv.ParseFloat(field.Values[0], 64)
				if err != nil {
					return nil, err
				}
			}
		}
		p.Sizes = append(p.Sizes, out)
	}
	raw, err = read("Const.txt")
	if err != nil {
		return nil, err
	}
	p.VictorySlavery, err = CompileNativeVictorySlavery(raw)
	if err != nil {
		return nil, err
	}
	tokens, err := lexRetailCTP2(string(raw), "Const.txt")
	if err != nil {
		return nil, err
	}
	c := &p.Constants
	floats := map[string]*float64{"BASE_WORKDAY": &c.BaseWorkday, "UNIT_WORKDAY": &c.UnitWorkday, "BASE_WAGES": &c.BaseWages, "UNIT_WAGES": &c.UnitWages, "BASE_RATIONS": &c.BaseRations, "UNIT_RATIONS": &c.UnitRations, "FRANCHISE_EFFECT": &c.FranchiseEffect, "BIO_INFECTION_PRODUCTION_COEF": &c.BioInfectionProductionCoef, "CLERIC_CONVERSION_FACTOR": &c.ClericConversionFactor, "TELEVANGELIST_CONVERSION_FACTOR": &c.TelevangelistConversionFactor}
	ints := map[string]*int{"RIOT_LEVEL": &c.RiotLevel, "VERY_HAPPY_THRESHOLD": &c.VeryHappyThreshold, "MAX_ABSOLUTE_GROWTH_RATE": &c.MaxAbsoluteGrowthRate}
	seen := map[string]bool{}
	for n, token := range tokens {
		f, i := floats[token.value], ints[token.value]
		if f == nil && i == nil {
			continue
		}
		if seen[token.value] || n+1 >= len(tokens) || tokens[n+1].line != token.line {
			return nil, fmt.Errorf("missing/duplicate native constant %s", token.value)
		}
		seen[token.value] = true
		if f != nil {
			*f, err = strconv.ParseFloat(tokens[n+1].value, 64)
		} else {
			var value int64
			value, err = strconv.ParseInt(tokens[n+1].value, 10, 32)
			*i = int(value)
		}
		if err != nil {
			return nil, err
		}
	}
	if len(seen) != len(floats)+len(ints) {
		return nil, fmt.Errorf("native economy constants incomplete")
	}
	raw, err = read("govern.txt")
	if err != nil {
		return nil, err
	}
	governments, err := ParseRetailRawRecords("govern.txt", raw, RetailCatalog{Kind: "government", Prefixes: []string{"GOVERNMENT_"}})
	if err != nil {
		return nil, err
	}
	for _, record := range governments {
		g := NativeEconomyGovernment{ID: record.ID, Values: map[string]float64{}}
		for _, key := range nativeGovernmentFieldsForVersion(version) {
			values := record.Values(key)
			if len(values) != 1 {
				return nil, fmt.Errorf("native government %s requires %s", record.ID, key)
			}
			value, err := strconv.ParseFloat(values[0], 64)
			if err != nil {
				return nil, err
			}
			g.Values[key] = value
		}
		p.Governments = append(p.Governments, g)
	}
	for _, table := range []struct {
		name, kind, prefix string
		target             *[]NativeEconomyAsset
	}{{"buildings.txt", "building", "IMPROVE_", &p.Buildings}, {"Wonder.txt", "wonder", "WONDER_", &p.Wonders}} {
		raw, err = read(table.name)
		if err != nil {
			return nil, err
		}
		records, err := ParseRetailRawRecords(table.name, raw, RetailCatalog{Kind: table.kind, Prefixes: []string{table.prefix}})
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			def, ok := runtime.ProductionDefinition(record.ID)
			if !ok || def.Kind != table.kind {
				return nil, fmt.Errorf("native economic asset references missing runtime record")
			}
			fields, err := json.Marshal(record.Fields)
			if err != nil {
				return nil, err
			}
			asset := NativeEconomyAsset{ID: record.ID, Cost: def.Cost, Upkeep: def.Upkeep, ObsoleteBy: append([]string{}, def.ObsoleteBy...), RawFields: fields}
			*table.target = append(*table.target, asset)
		}
	}
	next := runtime
	next.NativeEconomy = p
	// Import is not controller-policy activation; validate static closure using a
	// local owned difficulty copy, then normal runtime admission enforces its pin.
	if d := next.DifficultyEffects(); d != nil && d.ControllerPolicy != ControllerNeutralDifficultyV1 {
		next = cloneRuntime(next)
		next.DifficultyEffects().ControllerPolicy = ControllerNeutralDifficultyV1
	}
	if err := ValidateNativeEconomy(next); err != nil {
		return nil, err
	}
	return p, nil
}

func NativeEconomyGovernmentFields() []string {
	return append([]string(nil), nativeGovernmentFields...)
}
