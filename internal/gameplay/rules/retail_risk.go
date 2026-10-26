package rules

import (
	_ "embed"
	"fmt"
	"math"
	"strings"
)

//go:embed data/retail-risks.txt
var originalRiskData []byte

// RuntimeRisk pins original risks.txt probabilities and inclusive/exclusive turn
// bounds. Probabilities are integer percent (huts) or basis points (yearly).
type RuntimeRisk struct {
	ID                       string `json:"id"`
	HutBarbarian             int    `json:"hut_barbarian"`
	HutGold                  int    `json:"hut_gold"`
	HutAdvance               int    `json:"hut_advance"`
	HutUnit                  int    `json:"hut_unit"`
	HutCity                  int    `json:"hut_city"`
	HutSettler               int    `json:"hut_settler"`
	MinGold                  int    `json:"min_gold"`
	MaxGold                  int    `json:"max_gold"`
	MaxAdvancePrerequisites  int    `json:"max_advance_prerequisites"`
	MaxUnitPrerequisites     int    `json:"max_unit_prerequisites"`
	MaxHutBarbarians         int    `json:"max_hut_barbarians"`
	MaxSpontaneousBarbarians int    `json:"max_spontaneous_barbarians"`
	BarbarianChanceBPS       int    `json:"barbarian_chance_bps"`
	RankMin                  int    `json:"rank_min"`
	RankMax                  int    `json:"rank_max"`
	FirstTurn                int    `json:"first_turn"`
	LastTurn                 int    `json:"last_turn"`
	MinimumDistance          int    `json:"minimum_distance"`
}

func RetailRiskProfiles() ([]RuntimeRisk, error) { return ParseRetailRisks(originalRiskData) }

func ParseRetailRisks(data []byte) ([]RuntimeRisk, error) {
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(text, "4") {
		text = strings.TrimSpace(text[1:])
	}
	records, err := ParseRetailRawRecords("risks.txt", []byte(text), RetailCatalog{Kind: "risk", Prefixes: []string{"RISK_"}})
	if err != nil {
		return nil, err
	}
	ids := []string{"villages-only", "boring-hordes", "decent-hordes", "raging-hordes"}
	if len(records) != 4 {
		return nil, fmt.Errorf("expected four original risk records")
	}
	result := make([]RuntimeRisk, 4)
	for i, r := range records {
		if r.ID != "RISK_"+strings.ToUpper(strings.ReplaceAll(ids[i], "-", "_")) {
			return nil, fmt.Errorf("risk records must retain original IDs/order")
		}
		integer := func(key string) (int, error) { return retailRecordInt(r, key) }
		chance := func(key string, scale int) (int, error) {
			n, e := retailRecordFloat(r, key)
			if e != nil || n < 0 || n > 1 {
				return 0, fmt.Errorf("risk %s invalid %s", r.ID, key)
			}
			return int(math.Ceil(n * float64(scale))), nil
		}
		p := RuntimeRisk{ID: ids[i]}
		for key, target := range map[string]*int{"BARBARIAN_HUT_CHANCE": &p.HutBarbarian, "GOLD_HUT_CHANCE": &p.HutGold, "ADVANCE_HUT_CHANCE": &p.HutAdvance, "UNIT_HUT_CHANCE": &p.HutUnit, "CITY_HUT_CHANCE": &p.HutCity, "SETTLER_HUT_CHANCE": &p.HutSettler} {
			n, e := chance(key, 100)
			if e != nil {
				return nil, e
			}
			*target = n
		}
		p.BarbarianChanceBPS, err = chance("BARBARIAN_CHANCE", 10000)
		if err != nil {
			return nil, err
		}
		for key, target := range map[string]*int{"MIN_HUT_GOLD": &p.MinGold, "MAX_HUT_GOLD": &p.MaxGold, "MAX_HUT_ADVANCE_PREREQUISITES": &p.MaxAdvancePrerequisites, "MAX_UNIT_PREREQUISITES": &p.MaxUnitPrerequisites, "MAX_HUT_BARBARIANS": &p.MaxHutBarbarians, "MAX_SPONTANEOUS_BARBARIANS": &p.MaxSpontaneousBarbarians, "BARBARIAN_RANK_MIN": &p.RankMin, "BARBARIAN_RANK_MAX": &p.RankMax, "FIRST_BARBARIAN_TURN": &p.FirstTurn, "LAST_BARBARIAN_TURN": &p.LastTurn, "MINIMUM_BARBARIAN_DISTANCE": &p.MinimumDistance} {
			n, e := integer(key)
			if e != nil {
				return nil, e
			}
			*target = n
		}
		if err := ValidateRisk(&p); err != nil {
			return nil, err
		}
		result[i] = p
	}
	return result, nil
}

func ValidateRisk(p *RuntimeRisk) error {
	if p == nil {
		return nil
	}
	if p.ID == "" || p.MinGold < 0 || p.MaxGold < p.MinGold || p.MaxAdvancePrerequisites < 0 || p.MaxUnitPrerequisites < 0 || p.MaxHutBarbarians < 0 || p.MaxHutBarbarians > 8 || p.MaxSpontaneousBarbarians < 0 || p.MaxSpontaneousBarbarians > 8 || p.RankMin < 1 || p.RankMax < 0 || p.RankMin < p.RankMax || p.FirstTurn < 0 || p.LastTurn <= p.FirstTurn || p.MinimumDistance < 0 || p.BarbarianChanceBPS < 0 || p.BarbarianChanceBPS > 10000 {
		return fmt.Errorf("invalid barbarian risk profile")
	}
	total := 0
	for _, v := range []int{p.HutBarbarian, p.HutGold, p.HutAdvance, p.HutUnit, p.HutCity, p.HutSettler} {
		if v < 0 || v > 100 {
			return fmt.Errorf("invalid hut probability")
		}
		total += v
	}
	if total > 100 {
		return fmt.Errorf("hut probabilities exceed 100%%")
	}
	return nil
}
