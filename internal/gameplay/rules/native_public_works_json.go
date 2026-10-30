package rules

import (
	"encoding/json"
	"fmt"
)

// Optional getters are encoded by omission, not null. The initial key peek only
// determines which optional fields to expect; the streaming required decoder
// still rejects every duplicate/unknown/null/missing required field.
func decodeNativePublicWorksObject(raw []byte, required, optional map[string]any, scope string) error {
	if len(raw) > 8<<20 {
		return fmt.Errorf("%s exceeds byte bound", scope)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return err
	}
	for key, target := range optional {
		if _, present := keys[key]; present {
			required[key] = target
		}
	}
	return decodeRequiredRuntimeObject(raw, required, scope)
}

func (p *RuntimeNativePublicWorks) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativePublicWorks
	if err := decodeNativePublicWorksObject(raw, map[string]any{"version": &next.Version, "source_hash": &next.SourceHash, "records": &next.Records}, nil, "native public works"); err != nil {
		return err
	}
	if err := ValidateNativePublicWorks(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func (r *NativePublicWorksRecord) UnmarshalJSON(raw []byte) error {
	var next NativePublicWorksRecord
	required := map[string]any{
		"id": &next.ID, "class": &next.Class, "excludes": &next.Excludes, "level": &next.Level,
		"terraform_terrain": &next.TerraformTerrain, "cant_build_on": &next.CantBuildOn,
		"flags": &next.Flags, "effects": &next.Effects,
		"can_see": &next.CanSee, "int_border_radius": &next.IntBorderRadius, "squared_border_radius": &next.SquaredBorderRadius,
	}
	if err := decodeNativePublicWorksObject(raw, required, map[string]any{"default": &next.Default}, "native public works record"); err != nil {
		return err
	}
	*r = next
	return nil
}
func (e *NativePublicWorksEffect) UnmarshalJSON(raw []byte) error {
	var next NativePublicWorksEffect
	required := map[string]any{
		"terrains": &next.Terrains, "food": &next.Food, "production": &next.Production, "gold": &next.Gold,
		"cost": &next.Cost, "turns": &next.Turns, "enable_advance": &next.EnableAdvance,
		"obsolete_advances": &next.ObsoleteAdvances,
		"defense_bonus":     &next.DefenseBonus, "heal_rate": &next.HealRate, "vision_range": &next.VisionRange,
		"radar_range": &next.RadarRange, "freight": &next.Freight, "flags": &next.Flags,
	}
	if err := decodeNativePublicWorksObject(raw, required, map[string]any{"movement_cost": &next.MovementCost}, "native public works effect"); err != nil {
		return err
	}
	*e = next
	return nil
}
