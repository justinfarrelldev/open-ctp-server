package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
)

const CellCombatAftermathVersion = "ctp2-cell-combat-aftermath-v1"

// Raw probabilities are intentional: source assault compares an integer draw
// against a DOUBLE threshold, while veteran promotion truncates the threshold.
// Unknown/unselected constants are nil, never an invented zero probability.
type RuntimeCellCombatAftermath struct {
	Version                      string  `json:"version"`
	SourceSHA256                 string  `json:"source_sha256"`
	AssaultDestroyBuildingChance float64 `json:"assault_destroy_building_chance"`
	AssaultKillPopulationChance  float64 `json:"assault_kill_population_chance"`
	CombatVeteranChance          float64 `json:"combat_veteran_chance"`
}

func (p *RuntimeCellCombatAftermath) UnmarshalJSON(raw []byte) error {
	var next RuntimeCellCombatAftermath
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "source_sha256": &next.SourceSHA256, "assault_destroy_building_chance": &next.AssaultDestroyBuildingChance, "assault_kill_population_chance": &next.AssaultKillPopulationChance, "combat_veteran_chance": &next.CombatVeteranChance}, "cell combat aftermath"); err != nil {
		return err
	}
	if err := ValidateCellCombatAftermath(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func cloneCellCombatAftermath(p *RuntimeCellCombatAftermath) *RuntimeCellCombatAftermath {
	if p == nil {
		return nil
	}
	copy := *p
	return &copy
}

// Admit both combat source selectors in the same root pass; neither may be
// silently discarded by record-format compilation or duplicate/folded keys.

func ValidateCellCombatAftermath(p *RuntimeCellCombatAftermath) error {
	if p == nil {
		return nil
	}
	if p.Version != CellCombatAftermathVersion || !validOriginalAIHash(p.SourceSHA256) {
		return fmt.Errorf("invalid cell combat aftermath identity")
	}
	for _, chance := range []float64{p.AssaultDestroyBuildingChance, p.AssaultKillPopulationChance, p.CombatVeteranChance} {
		if chance < 0 || chance > 1 || math.IsNaN(chance) || math.IsInf(chance, 0) {
			return fmt.Errorf("unsafe cell combat aftermath probability")
		}
	}
	return nil
}

// CompileCellCombatAftermath binds the complete three-constant source family.
// A wholly absent family remains unselected for legacy pins/synthetic catalogs;
// a partially present or ambiguous family is an error, not inferred knowledge.
func CompileCellCombatAftermath(raw []byte) (*RuntimeCellCombatAftermath, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("cell combat aftermath source exceeds bound")
	}
	tokens, err := lexRetailCTP2(string(raw), "Const.txt")
	if err != nil {
		return nil, err
	}
	next := RuntimeCellCombatAftermath{Version: CellCombatAftermathVersion}
	sum := sha256.Sum256(raw)
	next.SourceSHA256 = hex.EncodeToString(sum[:])
	targets := map[string]*float64{"ASSAULT_DESTROY_BUILDING_CHANCE": &next.AssaultDestroyBuildingChance, "ASSAULT_KILL_POP_CHANCE": &next.AssaultKillPopulationChance, "COMBAT_VETERAN_CHANCE": &next.CombatVeteranChance}
	seen := map[string]bool{}
	for n, token := range tokens {
		target, known := targets[token.value]
		if !known {
			continue
		}
		if seen[token.value] || n+1 >= len(tokens) {
			return nil, fmt.Errorf("ambiguous cell combat aftermath constant %s", token.value)
		}
		seen[token.value] = true
		value, err := strconv.ParseFloat(tokens[n+1].value, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid cell combat aftermath constant %s", token.value)
		}
		*target = value
	}
	if len(seen) == 0 {
		return nil, nil
	}
	if len(seen) != len(targets) {
		return nil, fmt.Errorf("incomplete cell combat aftermath constants")
	}
	if err := ValidateCellCombatAftermath(&next); err != nil {
		return nil, err
	}
	return &next, nil
}
