package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
)

const NativeEconomyVersion = "ctp2-source-economy-v1"
const NativeEconomyVersionV2 = "ctp2-source-economy-v2"
const NativeEconomicPipelineV1 = "ctp2-source-economic-pipeline-v1"
const NativeEconomyGeometry = "ctp-server-rectangular-city-radius-v1"
const NativeEconomyDefaultMod = "ctp2-source-default-city-happiness-v1"

const NativeGoldStatsVersion = "ctp2-source-gold-statistics-v1"
const NativeSocialPolicyVersion = "ctp2-source-social-policy-v1"

type RuntimeNativeEconomy struct {
	Revolt              *NativeRevoltConstants             `json:"revolt,omitempty"`
	VictorySlavery      *NativeVictorySlavery              `json:"victory_slavery,omitempty"`
	PlayerHappiness     *RuntimeNativePlayerHappiness      `json:"player_happiness,omitempty"`
	SocialPolicyVersion string                             `json:"social_policy_version,omitempty"`
	GoldStatsVersion    string                             `json:"gold_stats_version,omitempty"`
	Infection           *NativeEconomicInfection           `json:"infection,omitempty"`
	WorldEcology        *NativeWorldEcology                `json:"world_ecology,omitempty"`
	PipelineGovernments []NativeEconomicPipelineGovernment `json:"pipeline_governments,omitempty"`
	PipelineConstants   *NativeEconomicPipelineConstants   `json:"pipeline_constants,omitempty"`
	PipelineVersion     string                             `json:"pipeline_version,omitempty"`
	Version             string                             `json:"version"`
	Geometry            string                             `json:"geometry"`
	ModPolicy           string                             `json:"mod_policy"`
	Constants           NativeEconomyConstants             `json:"constants"`
	Pops                []NativeEconomyPop                 `json:"pops"`
	Sizes               []NativeEconomyCitySize            `json:"sizes"`
	Governments         []NativeEconomyGovernment          `json:"governments"`
	Buildings           []NativeEconomyAsset               `json:"buildings"`
	Wonders             []NativeEconomyAsset               `json:"wonders"`
}

type NativeEconomyConstants struct {
	BaseWorkday                   float64 `json:"base_workday"`
	UnitWorkday                   float64 `json:"unit_workday"`
	BaseWages                     float64 `json:"base_wages"`
	UnitWages                     float64 `json:"unit_wages"`
	BaseRations                   float64 `json:"base_rations"`
	UnitRations                   float64 `json:"unit_rations"`
	RiotLevel                     int     `json:"riot_level"`
	VeryHappyThreshold            int     `json:"very_happy_threshold"`
	MaxAbsoluteGrowthRate         int     `json:"max_absolute_growth_rate"`
	FranchiseEffect               float64 `json:"franchise_effect"`
	BioInfectionProductionCoef    float64 `json:"bio_infection_production_coef"`
	ClericConversionFactor        float64 `json:"cleric_conversion_factor"`
	TelevangelistConversionFactor float64 `json:"televangelist_conversion_factor"`
}

type NativeEconomyPop struct {
	ID            string `json:"id"`
	EnableAdvance string `json:"enable_advance"`
	Science       int    `json:"science"`
	Happiness     int    `json:"happiness"`
	Food          int    `json:"food"`
	Production    int    `json:"production"`
	Commerce      int    `json:"commerce"`
}

type NativeEconomyCitySize struct {
	ID               string  `json:"id"`
	Population       int     `json:"population"`
	SquaredRadius    int     `json:"squared_radius"`
	IntRadius        int     `json:"int_radius"`
	VisionRadius     float64 `json:"vision_radius"`
	MaxWorkers       int     `json:"max_workers"`
	GrowthRate       int     `json:"growth_rate"`
	MinGrowthRate    int     `json:"min_growth_rate"`
	MaxSurplusFood   int     `json:"max_surplus_food"`
	BaseOvercrowding int     `json:"base_overcrowding"`
	BaseMaxPop       int     `json:"base_max_pop"`
}

type NativeEconomyGovernment struct {
	ID     string             `json:"id"`
	Values map[string]float64 `json:"values"`
}

// Full raw fields retain all economic behavior/presence and source references.
// Execution must explicitly reject an unsupported active economic field rather
// than drop it or borrow rounded RuntimeStarterEffect values.
type NativeEconomyAsset struct {
	ID         string          `json:"id"`
	Cost       int             `json:"cost"`
	Upkeep     int             `json:"upkeep"`
	ObsoleteBy []string        `json:"obsolete_by"`
	RawFields  json.RawMessage `json:"raw_fields"`
}

func (a NativeEconomyAsset) Fields() ([]RetailRawField, error) {
	var fields []RetailRawField
	decoder := json.NewDecoder(bytes.NewReader(a.RawFields))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fields); err != nil || fields == nil {
		return nil, fmt.Errorf("native economic source fields invalid")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("trailing native source fields")
	}
	return fields, nil
}

var nativeGovernmentFields = []string{"FoodCoef", "ProductionCoef", "GoldCoef", "KnowledgeCoef", "CrimeCoef", "CrimeOffset", "WorkdayExpectation", "PositiveWorkdayCoef", "NegativeWorkdayCoef", "WagesExpectation", "PositiveWagesCoef", "NegativeWagesCoef", "RationsExpectation", "PositiveRationsCoef", "NegativeRationsCoef", "TooManyCitiesThreshold", "TooManyCitiesCoefficient", "PollutionUnhappyCoef", "MaxMartialLawUnits", "MartialLawEffect", "MartialLawThreshold", "EmpireDistanceScale", "MinEmpireDistance", "MaxEmpireDistance", "ConquestDistressDecay", "OverseasCoef", "AtHomeRadius", "WarDiscontentMaxUnits", "WarDiscontentPerUnit"}

var nativeGovernmentFieldsV2 = append(append([]string(nil), nativeGovernmentFields...), "OverseasDefeatDecay", "OverseasDefeatCoef", "HomeDefeatDecay", "HomeDefeatCoef")

func nativeGovernmentFieldsForVersion(version string) []string {
	if version == NativeEconomyVersionV2 {
		return nativeGovernmentFieldsV2
	}
	return nativeGovernmentFields
}
func knownNativeEconomyVersion(version string) bool {
	return version == NativeEconomyVersion || version == NativeEconomyVersionV2
}

// Reject duplicates, null required values, unknown keys and absent scalar fields
// recursively BEFORE json.Unmarshal can collapse those distinctions. Optional
// raw-field values follow their existing source-preserving JSON shape.
func nativeJSONShape(raw []byte, typ reflect.Type) error {
	if typ == reflect.TypeOf(json.RawMessage{}) {
		var fields []RetailRawField
		if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
			return fmt.Errorf("native raw source fields required")
		}
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("null native economic field")
	}
	switch typ.Kind() {
	case reflect.Pointer:
		return nativeJSONShape(raw, typ.Elem())
	case reflect.Struct:
		decoder := json.NewDecoder(bytes.NewReader(raw))
		token, err := decoder.Token()
		if err != nil || token != json.Delim('{') {
			return fmt.Errorf("native economic object required")
		}
		fields := map[string]reflect.StructField{}
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			fields[name] = field
		}
		seen := map[string]bool{}
		for decoder.More() {
			token, err = decoder.Token()
			if err != nil {
				return err
			}
			key, ok := token.(string)
			field, known := fields[key]
			if !ok || !known || seen[key] {
				return fmt.Errorf("unknown/duplicate native economic field %v", token)
			}
			seen[key] = true
			var child json.RawMessage
			if err = decoder.Decode(&child); err != nil {
				return err
			}
			if err = nativeJSONShape(child, field.Type); err != nil {
				return err
			}
		}
		if _, err = decoder.Token(); err != nil {
			return err
		}
		if decoder.Decode(new(any)) != io.EOF {
			return fmt.Errorf("trailing native economic object")
		}
		for key, field := range fields {
			if !seen[key] && !strings.Contains(field.Tag.Get("json"), ",omitempty") {
				return fmt.Errorf("missing native economic %s", key)
			}
		}
	case reflect.Slice:
		var values []json.RawMessage
		if json.Unmarshal(raw, &values) != nil || len(values) > 65536 {
			return fmt.Errorf("invalid native economic array")
		}
		for _, value := range values {
			if err := nativeJSONShape(value, typ.Elem()); err != nil {
				return err
			}
		}
	case reflect.Map:
		decoder := json.NewDecoder(bytes.NewReader(raw))
		token, err := decoder.Token()
		if err != nil || token != json.Delim('{') {
			return fmt.Errorf("native economic map required")
		}
		seen := map[string]bool{}
		for decoder.More() {
			token, err = decoder.Token()
			if err != nil {
				return err
			}
			key := token.(string)
			if seen[key] {
				return fmt.Errorf("duplicate native economic map key")
			}
			seen[key] = true
			var child json.RawMessage
			if err = decoder.Decode(&child); err != nil {
				return err
			}
			if err = nativeJSONShape(child, typ.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}
func (p *RuntimeNativeEconomy) UnmarshalJSON(raw []byte) error {
	type plain RuntimeNativeEconomy
	if len(raw) > 4<<20 {
		return fmt.Errorf("native economy profile too large")
	}
	if err := nativeJSONShape(raw, reflect.TypeOf(plain{})); err != nil {
		return err
	}
	var next plain
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	if !knownNativeEconomyVersion(next.Version) {
		return fmt.Errorf("unsupported native economy version")
	}
	*p = RuntimeNativeEconomy(next)
	return nil
}

func ValidateNativeEconomy(runtime RuntimeRules) error {
	p := runtime.NativeEconomy
	if p != nil {
		if err := validateNativeRevoltConstants(p.Revolt); err != nil {
			return err
		}
	}
	if p == nil {
		return nil
	}
	if !knownNativeEconomyVersion(p.Version) || p.Geometry != NativeEconomyGeometry || p.ModPolicy != NativeEconomyDefaultMod || runtime.PopulationVersion != "" {
		return fmt.Errorf("unsupported/ambiguous native economy profile")
	}
	if err := ValidateNativeVictorySlavery(p.VictorySlavery); err != nil {
		return err
	}
	if p.PlayerHappiness != nil {
		if p.Version != NativeEconomyVersionV2 {
			return fmt.Errorf("player happiness requires native country history")
		}
		if err := ValidateNativePlayerHappiness(p.PlayerHappiness); err != nil {
			return err
		}
	}
	if p.SocialPolicyVersion != "" && (p.SocialPolicyVersion != NativeSocialPolicyVersion || p.Version != NativeEconomyVersionV2 || p.PipelineVersion != NativeEconomicPipelineV1) {
		return fmt.Errorf("unsupported native social-policy effects")
	}
	if p.GoldStatsVersion != "" && (p.GoldStatsVersion != NativeGoldStatsVersion || p.Version != NativeEconomyVersionV2) {
		return fmt.Errorf("unsupported native Gold statistics profile")
	}
	if p.PipelineVersion != "" && (p.PipelineVersion != NativeEconomicPipelineV1 || p.Version != NativeEconomyVersionV2) {
		return fmt.Errorf("unsupported native economic pipeline")
	}
	if p.Infection != nil {
		if p.PipelineVersion != NativeEconomicPipelineV1 {
			return fmt.Errorf("infection without native pipeline")
		}
		if err := validateNativeEconomicInfection(p.Infection); err != nil {
			return err
		}
	}
	if p.WorldEcology != nil {
		if p.PipelineVersion != NativeEconomicPipelineV1 {
			return fmt.Errorf("world ecology without native pipeline")
		}
		if err := validateNativeWorldEcology(p.WorldEcology); err != nil {
			return err
		}
		for _, transition := range p.WorldEcology.Warming {
			if _, known := runtime.Movement.Terrain(transition.From); !known {
				return fmt.Errorf("unknown native warming terrain")
			}
			if _, known := runtime.Movement.Terrain(transition.To); !known {
				return fmt.Errorf("unknown native warming target")
			}
		}
	}
	if p.PipelineVersion != "" {
		if err := validateNativePipelineConstants(p.PipelineConstants); err != nil {
			return err
		}
		if len(p.PipelineGovernments) != len(p.Governments) {
			return fmt.Errorf("pipeline government cohort incomplete")
		}
		seen := map[string]bool{}
		for _, g := range p.PipelineGovernments {
			if math.IsNaN(g.ConquestDistress) || math.IsInf(g.ConquestDistress, 0) || math.Abs(g.ConquestDistress) > 1e6 || seen[g.ID] || math.IsNaN(g.PollutionCoefficient) || math.IsInf(g.PollutionCoefficient, 0) || g.PollutionCoefficient < 0 || g.PollutionCoefficient > 1e6 {
				return fmt.Errorf("invalid pipeline government")
			}
			seen[g.ID] = true
		}
		for _, g := range p.Governments {
			if !seen[g.ID] {
				return fmt.Errorf("missing pipeline government coefficient")
			}
		}
	} else if p.PipelineConstants != nil || p.PipelineGovernments != nil {
		return fmt.Errorf("unbound pipeline constants")
	}
	if d := runtime.DifficultyEffects(); d != nil && d.ControllerPolicy != ControllerNeutralDifficultyV1 {
		return fmt.Errorf("native economy requires controller-neutral difficulty")
	}
	c := reflect.ValueOf(p.Constants)
	for i := 0; i < c.NumField(); i++ {
		field := c.Field(i)
		value := 0.0
		if field.Kind() == reflect.Float64 {
			value = field.Float()
		} else {
			value = float64(field.Int())
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1e6 {
			return fmt.Errorf("invalid native economy constant")
		}
	}
	if p.Constants.MaxAbsoluteGrowthRate <= 0 || len(p.Pops) == 0 || len(p.Pops) > 65536 || len(p.Sizes) == 0 || len(p.Sizes) > 128 {
		return fmt.Errorf("missing/unbounded native economy tables")
	}
	advances := map[string]bool{"": true}
	for _, a := range runtime.Advances {
		advances[a.ID] = true
	}
	seen := map[string]bool{}
	for _, pop := range p.Pops {
		if !validAIName(pop.ID) || seen[pop.ID] || !advances[pop.EnableAdvance] {
			return fmt.Errorf("invalid native population ID/reference")
		}
		seen[pop.ID] = true
		for _, v := range []int{pop.Science, pop.Happiness, pop.Food, pop.Production, pop.Commerce} {
			if v < 0 || v > 1e6 {
				return fmt.Errorf("invalid native specialist coefficient")
			}
		}
	}
	seen = map[string]bool{}
	previous := NativeEconomyCitySize{Population: -1, MaxWorkers: -1, IntRadius: -1, SquaredRadius: -1}
	for _, s := range p.Sizes {
		if !validAIName(s.ID) || seen[s.ID] || s.Population < 0 || s.Population > math.MaxInt32 || s.MaxWorkers < 0 || s.MaxWorkers > math.MaxInt32 || s.Population < previous.Population || s.MaxWorkers < previous.MaxWorkers || s.IntRadius < previous.IntRadius || s.IntRadius > 64 || s.SquaredRadius < previous.SquaredRadius || s.SquaredRadius > 2*s.IntRadius*s.IntRadius || s.GrowthRate < 0 || s.MinGrowthRate < 0 || s.MaxSurplusFood <= 0 || s.BaseOvercrowding < 0 || s.BaseMaxPop <= s.BaseOvercrowding || math.IsNaN(s.VisionRadius) || math.IsInf(s.VisionRadius, 0) || s.VisionRadius < 0 {
			return fmt.Errorf("invalid/unordered native city-size table")
		}
		seen[s.ID] = true
		previous = s
	}
	if len(p.Governments) != len(runtime.Governments) {
		return fmt.Errorf("incomplete native government table")
	}
	seen = map[string]bool{}
	for _, g := range p.Governments {
		if _, ok := runtime.Government(g.ID); !ok || seen[g.ID] || len(g.Values) != len(nativeGovernmentFieldsForVersion(p.Version)) {
			return fmt.Errorf("native government closure mismatch")
		}
		seen[g.ID] = true
		for _, field := range nativeGovernmentFieldsForVersion(p.Version) {
			v, ok := g.Values[field]
			if p.Version == NativeEconomyVersionV2 && (field == "HomeDefeatDecay" || field == "OverseasDefeatDecay") && (v < 0 || v > 1) {
				return fmt.Errorf("invalid native defeat decay")
			}
			if p.Version == NativeEconomyVersionV2 && (field == "HomeDefeatCoef" || field == "OverseasDefeatCoef") && v < 0 {
				return fmt.Errorf("invalid native defeat coefficient")
			}

			switch field {
			case "CrimeOffset", "WorkdayExpectation", "WagesExpectation", "RationsExpectation", "TooManyCitiesThreshold", "MaxMartialLawUnits", "MartialLawThreshold", "MinEmpireDistance", "MaxEmpireDistance", "AtHomeRadius", "WarDiscontentMaxUnits":
				if math.Trunc(v) != v {
					return fmt.Errorf("fractional native integer government field %s", field)
				}
			}
			if !ok || math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
				return fmt.Errorf("missing/invalid native government %s", field)
			}
		}
	}
	for _, table := range []struct {
		kind   string
		assets []NativeEconomyAsset
	}{{"building", p.Buildings}, {"wonder", p.Wonders}} {
		count := 0
		for _, def := range runtime.Production {
			if def.Kind == table.kind {
				count++
			}
		}
		if count != len(table.assets) {
			return fmt.Errorf("incomplete native %s table", table.kind)
		}
		seen = map[string]bool{}
		for _, asset := range table.assets {
			def, ok := runtime.ProductionDefinition(asset.ID)
			if !ok || def.Kind != table.kind || seen[asset.ID] || asset.Cost != def.Cost || asset.Upkeep != def.Upkeep || asset.Cost < 0 || asset.Upkeep < 0 || asset.Cost > math.MaxInt32 || asset.Upkeep > math.MaxInt32 {
				return fmt.Errorf("native asset pin mismatch")
			}
			seen[asset.ID] = true
			for _, id := range asset.ObsoleteBy {
				if !advances[id] {
					return fmt.Errorf("native obsolete advance missing")
				}
			}
			fields, err := asset.Fields()
			if err != nil {
				return err
			}
			for _, field := range fields {
				if field.Key == "EnableAdvance" || field.Key == "ObsoleteAdvance" {
					if len(field.Values) != 1 || !advances[field.Values[0]] {
						return fmt.Errorf("native asset advance missing")
					}
				}
				if field.Key == "PrerequisiteBuilding" || field.Key == "BuildingEverywhere" {
					if len(field.Values) != 1 {
						return fmt.Errorf("native building reference malformed")
					}
					target, ok := runtime.ProductionDefinition(field.Values[0])
					if !ok || target.Kind != "building" {
						return fmt.Errorf("native building reference missing")
					}
				}
			}
		}
	}
	return nil
}
