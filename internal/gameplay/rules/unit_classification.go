package rules

import (
	"fmt"
	"strings"
)

const OriginalUnitClassVersion = "ctp2-2003-unit-class-v1"

// RuntimeUnitClass preserves public static source flags that cannot be inferred
// from a lossy movement domain, role label or absence of a gameplay effect.
// A missing legacy profile is unavailable, not a default original class.
type RuntimeUnitClass struct {
	Version        string `json:"version"`
	VisionStandard bool   `json:"vision_standard"`
	Civilian       bool   `json:"civilian"`
	CanCaptureCity bool   `json:"can_capture_city"`
	SeaMovement    bool   `json:"sea_movement"`
	CanBombard     bool   `json:"can_bombard"`
	Nuclear        bool   `json:"nuclear"`
}

func validateOriginalUnitClass(profile *RuntimeUnitClass) error {
	if profile != nil && profile.Version != OriginalUnitClassVersion {
		return fmt.Errorf("unsupported original unit classification version")
	}
	return nil
}
func projectOriginalUnitClass(unit RetailUnit) *RuntimeUnitClass {
	standard := retailUnitFieldHasValue(unit.RawFields, "VisionClass", "Standard")
	if len(unit.FieldsByKey("VisionClass")) == 0 {
		standard = strings.EqualFold(unit.VisionClass, "Standard")
	}
	return &RuntimeUnitClass{Version: OriginalUnitClassVersion, VisionStandard: standard, Civilian: retailContainsString(unit.Flags, "Civilian"), CanCaptureCity: !retailContainsString(unit.Flags, "CantCaptureCity"), SeaMovement: retailContainsString(unit.MovementTypes, "Sea"), CanBombard: len(retailUnitCanBombardEffects(unit.RawFields)) > 0, Nuclear: len(unit.FieldsByKey("NuclearAttack")) > 0}
}
