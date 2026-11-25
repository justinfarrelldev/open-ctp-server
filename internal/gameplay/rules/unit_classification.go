package rules

import (
	"fmt"
	"strings"
)

const OriginalUnitClassVersion = "ctp2-2003-unit-class-v1"

// Corrects ArmyData::Fight's over-broad zero-melee shortcut without conflating
// the combat constructor's tactical NONCOMBAT kind with civilian eligibility.
const CellNoncombatPolicyVersion = "ctp2-cell-noncombat-policy-v1"

// CellNoncombatOverrun uses already-pinned imported traits, not a role/name
// guess from a mutable unit. Known lifecycle/military exclusions remain effective
// even without a source-class profile. Only absence of any such evidence preserves
// bare-legacy handling; an unsupported class never falls into legacy guesses.
func (unit RuntimeUnitDefinition) CellNoncombatOverrun() (eligible, known bool) {
	if p := unit.TacticalClass; p != nil {
		// A raw positive (possibly fractional) source attack must not disappear
		// behind the legacy integer mirror and grant an unarmed overrun.
		if ValidateUnitTacticalClass(p) != nil || p.Attack > 0 || p.Ranged > 0 {
			return false, true
		}
	}
	if unit.Attack > 0 || unit.Ranged > 0 || unit.TransportCapacity > 0 {
		return false, true
	}
	for _, effect := range unit.Effects {
		if effect.Kind == "is_trader" || effect.Kind == "has_pop_and_can_build" {
			return false, true
		}
	}
	if unit.OriginalClass == nil {
		// Without explicit civilian/specialist evidence, known base defense is
		// not permission to turn a modified zero-stat legacy unit into an overrun.
		return false, unit.Defense > 0 || unit.TacticalClass != nil || unit.CanFight != nil
	}
	if unit.OriginalClass.Version != OriginalUnitClassVersion {
		return false, true
	}
	return unit.OriginalClass.Civilian || unit.IsSpecialForces && unit.Role == "UNIT_CATEGORY_SPECIAL", true
}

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
