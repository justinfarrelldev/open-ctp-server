package rules

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
)

const NativeNoCheatDifficultyVersion = "ctp2-native-no-cheat-difficulty-v1"

// RuntimeNativeDifficultyPolicy extends the controller-neutral economy only for
// selected native pins. The ordinary world score cap is not a controller bonus.
// A missing policy on an old pin is not evidence of zero or of no cheats.
type RuntimeNativeDifficultyPolicy struct {
	Version      string `json:"version"`
	MaxSameTiles int    `json:"max_same_tiles"`
}

func (p *RuntimeNativeDifficultyPolicy) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeDifficultyPolicy
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "max_same_tiles": &next.MaxSameTiles}, "native difficulty policy"); err != nil {
		return err
	}
	if err := next.validate(); err != nil {
		return err
	}
	*p = next
	return nil
}

func (p RuntimeNativeDifficultyPolicy) validate() error {
	if p.Version != NativeNoCheatDifficultyVersion || p.MaxSameTiles < 0 || p.MaxSameTiles > math.MaxInt32 {
		return fmt.Errorf("unsupported native no-cheat difficulty policy or invalid world score cap")
	}
	return nil
}

func CompileNativeDifficultyPolicy(constants []byte) (*RuntimeNativeDifficultyPolicy, error) {
	tokens, err := lexRetailCTP2(string(constants), "Const.txt")
	if err != nil {
		return nil, err
	}
	var p *RuntimeNativeDifficultyPolicy
	for i, t := range tokens {
		if t.value != "MAX_SAME_TILES" {
			continue
		}
		if p != nil || i+1 == len(tokens) || t.line != tokens[i+1].line ||
			i > 0 && tokens[i-1].line == t.line || i+2 < len(tokens) && tokens[i+2].line == t.line {
			return nil, fmt.Errorf("malformed or duplicate native MAX_SAME_TILES")
		}
		cap, err := strconv.ParseInt(tokens[i+1].value, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid native MAX_SAME_TILES: %w", err)
		}
		p = &RuntimeNativeDifficultyPolicy{Version: NativeNoCheatDifficultyVersion, MaxSameTiles: int(cap)}
		if err := p.validate(); err != nil {
			return nil, err
		}
	}
	if p == nil {
		return nil, fmt.Errorf("native MAX_SAME_TILES source unavailable")
	}
	return p, nil
}

func validateNativeDifficultyPolicy(runtime RuntimeRules) error {
	p := runtime.NativeDifficultyPolicy
	if p == nil {
		return nil
	}
	if err := p.validate(); err != nil {
		return err
	}
	if runtime.Family != "retail" || runtime.NativeController == nil || runtime.NativeSourceEventsVersion != NativeSourceEventsVersion ||
		runtime.NativeUnitMovementVersion != NativeUnitMovementVersion || runtime.NativeUnitHealthVersion != NativeUnitHealthVersion || runtime.NativeUnitResetVersion != NativeUnitResetVersion ||
		runtime.NativeConnectivity == nil || runtime.NativeUnitVision == nil || runtime.NativeTurnConstants == nil || runtime.NativeReadiness == nil ||
		runtime.CombatModifierAbsence == nil || runtime.Movement.SettlementScoreVersion != CellSettlementScoreVersion {
		return fmt.Errorf("native no-cheat difficulty requires source gameplay, physical and combat policies")
	}
	for _, unit := range runtime.Units {
		if unit.NativeBegin == nil || unit.NativeSettlement == nil || unit.NativeMovement == nil || unit.NativeHealth == nil {
			return fmt.Errorf("native no-cheat difficulty requires actual physical source record %q", unit.ID)
		}
	}
	unit, known := runtime.Unit(runtime.Starter.TypeID)
	if !known || unit.NativeSettlement == nil || !unit.NativeSettlement.Land || !reflect.DeepEqual(runtime.Starter, runtimeStarterFromUnit(unit)) {
		return fmt.Errorf("native no-cheat difficulty requires the shared source settler, without a physical starter override")
	}
	if runtime.StartingAdvances == nil || len(runtime.StartingAdvances.Difficulties) != len(startingDifficultyIDs) {
		return fmt.Errorf("native no-cheat difficulty requires all source difficulty records")
	}
	for _, row := range runtime.StartingAdvances.Difficulties {
		if row.Effects == nil || row.Effects.ControllerPolicy != ControllerNeutralDifficultyV1 || row.Effects.AIAdjustmentPolicy != sourceAIAdjustmentPolicy {
			return fmt.Errorf("native no-cheat difficulty requires admitted controller-neutral DiffDB record %q", row.ID)
		}
	}
	return nil
}

// These selected inputs drive actual startup/economic/world effects. They are
// non-optional in the runtime encoding: zero is not proof of a missing field.
func validateNativeDifficultyStartingAdvancesJSON(raw []byte) error {
	var version, id json.RawMessage
	var rows []json.RawMessage
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &version, "difficulty_id": &id, "difficulties": &rows}, "native starting advances"); err != nil {
		return err
	}
	for _, row := range rows {
		var id, human, ai, chances, effects json.RawMessage
		if err := decodeRequiredRuntimeObject(row, map[string]any{"id": &id, "max_human_advances": &human, "max_ai_advances": &ai, "chances": &chances, "effects": &effects}, "native difficulty record"); err != nil {
			return err
		}
		keys := []string{
			"controller_policy", "ai_adjustment_policy", "base_score", "big_city_scale", "big_city_offset",
			"ai_starting_units", "extra_settler_threshold", "base_contentment", "science_handicap",
			"starting_gold", "ai_starting_gold", "ai_starting_public_works", "riot_chance",
			"human_science_bonus", "human_food_bonus", "distance_from_capitol", "ai_distance_from_capitol",
			"pollution", "min_behind", "max_behind", "min_ahead", "max_ahead", "technology", "production", "gold",
		}
		required := make(map[string]any, len(keys))
		for _, key := range keys {
			required[key] = new(json.RawMessage) // typed validation follows projection decoding
		}
		var score json.RawMessage
		if err := decodeRuntimeObject(effects, required, map[string]any{"score": &score}, "native DiffDB effects"); err != nil {
			return err
		}
	}
	return nil
}
