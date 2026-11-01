package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

const NativeUnitResetVersion = "ctp2-source-unit-reset-v1"

// SourceUnitResetMovement is UnitData::ResetMovement's arithmetic only. It does
// not reset flags, refuel, kill, or authorize a callback. MaxHPr is a separately
// stored source value, not a reciprocal derived from a modified maximum HP.
func SourceUnitResetMovement(definition RuntimeUnitDefinition, health float64, wonderBoat, featBoat int) (float64, error) {
	movement, hp, mobility := definition.NativeMovement, definition.NativeHealth, definition.Mobility
	if movement == nil || hp == nil || mobility == nil || mobility.Version != OriginalUnitMobilityVersion {
		return 0, fmt.Errorf("source movement reset metadata unavailable")
	}
	if err := ValidateRuntimeUnitMobility(mobility); err != nil {
		return 0, err
	}
	if err := ValidateNativeUnitMovement(movement, definition.ID); err != nil {
		return 0, err
	}
	if err := ValidateNativeUnitHealth(hp, definition.ID); err != nil {
		return 0, err
	}
	if movement.SourceSHA256 != hp.SourceSHA256 || movement.SourceIndex != hp.SourceIndex {
		return 0, fmt.Errorf("source movement reset metadata binding differs")
	}
	current := movement.Maximum
	if !movement.LossMoveNone {
		if health < 0 || health > math.MaxInt32 || math.IsNaN(health) || math.IsInf(health, 0) {
			return 0, fmt.Errorf("source movement reset health unavailable")
		}
		current = movement.Maximum * health * hp.MaximumReciprocal
		if movement.LossMoveTwo {
			current = math.Max(2, current)
		}
	}
	if mobility.Movement&(NativeMoveSea|NativeMoveShallowWater) != 0 {
		current += float64(max(0, wonderBoat))
		current += float64(max(0, featBoat))
	}
	if current < 0 || current > math.MaxInt32 || math.IsNaN(current) || math.IsInf(current, 0) {
		return 0, fmt.Errorf("source movement reset overflow")
	}
	return current, nil
}

func validateNativeUnitResetRuntime(runtime RuntimeRules) error {
	if runtime.NativeUnitResetVersion == "" {
		return nil
	}
	if runtime.NativeUnitResetVersion != NativeUnitResetVersion || runtime.NativeUnitMovementVersion != NativeUnitMovementVersion {
		return fmt.Errorf("source unit reset requires exact movement profile")
	}
	return nil
}

func validateNativeUnitResetJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen, records := false, false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := key.(string)
		records = records || strings.EqualFold(name, "records")
		if !strings.EqualFold(name, "native_unit_reset_version") {
			continue
		}
		var version string
		if seen || name != "native_unit_reset_version" || json.Unmarshal(value, &version) != nil || version != NativeUnitResetVersion {
			return fmt.Errorf("ambiguous/unsupported source unit reset profile")
		}
		seen = true
	}
	if records && seen {
		return fmt.Errorf("source unit reset requires explicit runtime projection")
	}
	return nil
}
