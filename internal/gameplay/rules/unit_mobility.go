package rules

import (
	"fmt"
	"strings"
)

const OriginalUnitMobilityVersion = "ctp2-2003-unit-mobility-v1"

type NativeMovementMask uint32

const (
	NativeMoveLand NativeMovementMask = 1 << iota
	NativeMoveSea
	NativeMoveAir
	NativeMoveMountain
	NativeMoveTrade
	NativeMoveShallowWater
	NativeMoveSpace
)
const allNativeMovement = NativeMoveLand | NativeMoveSea | NativeMoveAir | NativeMoveMountain | NativeMoveTrade | NativeMoveShallowWater | NativeMoveSpace

type NativeSizeMask uint8

const (
	NativeSizeSmall NativeSizeMask = 1 << iota
	NativeSizeMedium
	NativeSizeLarge
)
const allNativeSizes = NativeSizeSmall | NativeSizeMedium | NativeSizeLarge

type NativeCarryMask uint16

const (
	NativeCarrySmallLand NativeCarryMask = 1 << iota
	NativeCarryMedLand
	NativeCarryLargeLand
	NativeCarrySmallAir
	NativeCarryMedAir
	NativeCarryLargeAir
	NativeCarrySmallWater
	NativeCarryMedWater
	NativeCarryLargeWater
	NativeCarrySmallSpace
	NativeCarryMedSpace
	NativeCarryLargeSpace
)
const allNativeCarry = NativeCarrySmallLand | NativeCarryMedLand | NativeCarryLargeLand | NativeCarrySmallAir | NativeCarryMedAir | NativeCarryLargeAir | NativeCarrySmallWater | NativeCarryMedWater | NativeCarryLargeWater | NativeCarrySmallSpace | NativeCarryMedSpace | NativeCarryLargeSpace

// RuntimeUnitMobility preserves public record masks that a lossy movement
// domain/default cargo size cannot reconstruct. Nil legacy metadata is unknown;
// a present zero mask is a KNOWN absence. Source size precedence is separate.
type RuntimeUnitMobility struct {
	Version  string             `json:"version"`
	Movement NativeMovementMask `json:"movement"`
	Sizes    NativeSizeMask     `json:"sizes"`
	Carry    NativeCarryMask    `json:"carry"`
}

// ValidateRuntimeUnitMobility admits nil legacy metadata but rejects any
// supplied unknown version/reserved bit. It does not infer absent capabilities.
func ValidateRuntimeUnitMobility(profile *RuntimeUnitMobility) error {
	if profile != nil && (profile.Version != OriginalUnitMobilityVersion || profile.Movement&^allNativeMovement != 0 || profile.Sizes&^allNativeSizes != 0 || profile.Carry&^allNativeCarry != 0) {
		return fmt.Errorf("unsupported original unit mobility version/bits")
	}
	return nil
}
func projectOriginalUnitMobility(unit RetailUnit) *RuntimeUnitMobility {
	movements := unit.MovementTypes
	sizes := []string(nil)
	if fields := unit.FieldsByKey("MovementType"); len(fields) > 0 {
		movements = nil
		for _, field := range fields {
			movements = append(movements, field.Values...)
		}
	}
	if fields := unit.FieldsByKey("Size"); len(fields) > 0 {
		for _, field := range fields {
			sizes = append(sizes, field.Values...)
		}
	} else if unit.Size != "" {
		sizes = []string{unit.Size}
	}
	profile := &RuntimeUnitMobility{Version: OriginalUnitMobilityVersion}
	for _, movement := range movements {
		switch strings.ToLower(movement) {
		case "land":
			profile.Movement |= NativeMoveLand
		case "sea":
			profile.Movement |= NativeMoveSea
		case "air":
			profile.Movement |= NativeMoveAir
		case "mountain":
			profile.Movement |= NativeMoveMountain
		case "trade":
			profile.Movement |= NativeMoveTrade
		case "shallowwater":
			profile.Movement |= NativeMoveShallowWater
		case "space":
			profile.Movement |= NativeMoveSpace
		default:
			return nil
		}
	}
	for _, size := range sizes {
		switch strings.ToLower(size) {
		case "small":
			profile.Sizes |= NativeSizeSmall
		case "medium":
			profile.Sizes |= NativeSizeMedium
		case "large":
			profile.Sizes |= NativeSizeLarge
		default:
			return nil
		}
	}
	carries := unit.CanCarry
	if fields := unit.FieldsByKey("CanCarry"); len(fields) > 0 {
		carries = nil
		for _, field := range fields {
			carries = append(carries, field.Values...)
		}
	}
	for _, carry := range carries {
		switch strings.ToLower(carry) {
		case "smallland":
			profile.Carry |= NativeCarrySmallLand
		case "medland":
			profile.Carry |= NativeCarryMedLand
		case "largeland":
			profile.Carry |= NativeCarryLargeLand
		case "smallair":
			profile.Carry |= NativeCarrySmallAir
		case "medair":
			profile.Carry |= NativeCarryMedAir
		case "largeair":
			profile.Carry |= NativeCarryLargeAir
		case "smallwater":
			profile.Carry |= NativeCarrySmallWater
		case "medwater":
			profile.Carry |= NativeCarryMedWater
		case "largewater":
			profile.Carry |= NativeCarryLargeWater
		case "smallspace":
			profile.Carry |= NativeCarrySmallSpace
		case "medspace":
			profile.Carry |= NativeCarryMedSpace
		case "largespace":
			profile.Carry |= NativeCarryLargeSpace
		default:
			return nil
		}
	}
	// A modified loader may admit extension fields. Preserve ordinary import
	// behavior, but never certify unsupported masks by silently dropping bits.
	return profile
}

// OriginalUnitCanCarry ports Unit::UnitCanCarry's record-only predicate. Slots,
// ownership, position, loading commands and mutable cargo remain separate. Nil
// legacy masks stay unknown unless an independent known no-capability reason
// settles the result; no domain/size default manufactures source eligibility.
func OriginalUnitCanCarry(transport, passenger RuntimeUnitDefinition) (bool, bool, error) {
	for _, profile := range []*RuntimeUnitMobility{transport.Mobility, passenger.Mobility} {
		if err := ValidateRuntimeUnitMobility(profile); err != nil {
			return false, false, err
		}
	}
	carrier, unit := transport.Mobility, passenger.Mobility
	if carrier != nil && carrier.Carry == 0 || unit != nil && unit.Sizes == 0 {
		return false, true, nil
	}
	if carrier == nil || unit == nil {
		return false, false, nil
	}
	var size uint
	switch {
	case unit.Sizes&NativeSizeSmall != 0:
		size = 0
	case unit.Sizes&NativeSizeMedium != 0:
		size = 1
	case unit.Sizes&NativeSizeLarge != 0:
		size = 2
	}
	for _, pair := range []struct {
		movement NativeMovementMask
		small    NativeCarryMask
	}{{NativeMoveLand, NativeCarrySmallLand}, {NativeMoveAir, NativeCarrySmallAir}, {NativeMoveSea, NativeCarrySmallWater}, {NativeMoveSpace, NativeCarrySmallSpace}} {
		if unit.Movement&pair.movement != 0 && carrier.Carry&(pair.small<<size) != 0 {
			return true, true, nil
		}
	}
	return false, true, nil
}
