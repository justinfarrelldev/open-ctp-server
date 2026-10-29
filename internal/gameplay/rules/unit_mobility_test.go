package rules

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// UnitRecord MovementType/Size bitsets, ArmyData::GetMovementType intersection
// and UnitCanCarry: Sea differs from ShallowWater, Mountain is not inferred
// Land, and no Size bit is not an invented Small cargo capability.
func TestOriginalUnitMobilityPreservesAllNativeBitsAndSizePresence(t *testing.T) {
	unit := RetailUnit{MovementTypes: []string{"Land", "Sea", "Air", "Mountain", "Trade", "ShallowWater", "Space"}, Size: "Small", RawFields: []RetailRawField{{Key: "Size", Values: []string{"Small"}}, {Key: "Size", Values: []string{"Medium"}}, {Key: "Size", Values: []string{"Large"}}}}
	profile := projectRetailUnit(unit).Mobility
	if profile == nil || profile.Version != OriginalUnitMobilityVersion || profile.Movement != NativeMoveLand|NativeMoveSea|NativeMoveAir|NativeMoveMountain|NativeMoveTrade|NativeMoveShallowWater|NativeMoveSpace || profile.Sizes != NativeSizeSmall|NativeSizeMedium|NativeSizeLarge {
		t.Fatalf("native mobility/size bits=%+v", profile)
	}
	profile = projectRetailUnit(RetailUnit{MovementTypes: []string{"ShallowWater", "Mountain"}}).Mobility
	if profile == nil || profile.Movement != NativeMoveShallowWater|NativeMoveMountain || profile.Sizes != 0 {
		t.Fatal("lossy domain/default Small replaced exact native movement/size absence")
	}
	if projectRetailUnit(RetailUnit{MovementTypes: []string{"extension"}}).Mobility != nil {
		t.Fatal("unsupported nonnative movement was silently certified as complete native metadata")
	}
}
func TestSelectedOriginalUnitMobilityCarrierAndFighterLiteralMasks(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected original-schema installation is opt-in, not independently authenticated")
	}
	source, err := LoadRetailRulesFromDirectory(filepath.Join(root, "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(source)
	var carrier, fighter RuntimeUnitDefinition
	for _, unit := range runtime.Units {
		if unit.Mobility == nil {
			t.Fatalf("selected %s native masks unavailable", unit.ID)
		}
		if unit.ID == "UNIT_AIRCRAFT_CARRIER" {
			carrier = unit
		}
		if unit.ID == "UNIT_FIGHTER" {
			fighter = unit
		}
	}
	if carrier.Mobility == nil || carrier.Mobility.Movement != NativeMoveSea|NativeMoveShallowWater || carrier.Mobility.Sizes != NativeSizeLarge || carrier.Mobility.Carry != NativeCarrySmallAir|NativeCarryMedAir || carrier.TransportCapacity != 5 || fighter.Mobility == nil || fighter.Mobility.Movement != NativeMoveAir || fighter.Mobility.Sizes != NativeSizeMedium {
		t.Fatalf("selected literal carrier/fighter mobility profiles=%+v %+v", carrier.Mobility, fighter.Mobility)
	}
	allowed, known, err := OriginalUnitCanCarry(carrier, fighter)
	if err != nil || !known || !allowed {
		t.Fatal("selected aircraft carrier cannot carry its native medium fighter type")
	}
}

func TestOriginalUnitMobilityLegacyOmissionAndStrictVersionMaskAdmission(t *testing.T) {
	runtime := settlementRuntimeFixture()
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"mobility"`)) {
		t.Fatal("legacy rules acquired native movement/cargo masks")
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	if compiled.Units[0].Mobility != nil {
		t.Fatal("legacy absence became an inferred native profile")
	}
	for _, bad := range []*RuntimeUnitMobility{{Version: "future"}, {Version: OriginalUnitMobilityVersion, Movement: NativeMovementMask(1 << 31)}, {Version: OriginalUnitMobilityVersion, Sizes: NativeSizeMask(128)}, {Version: OriginalUnitMobilityVersion, Carry: NativeCarryMask(1 << 15)}} {
		runtime.Units[0].Mobility = bad
		raw, hash, err = CanonicalRuntimeDefinitions(runtime)
		if err != nil {
			continue
		}
		if _, err := CompileRuntime(raw, hash); err == nil {
			t.Fatal("unsupported native mobility version/bits accepted")
		}
	}
	runtime.Units[0].Mobility = &RuntimeUnitMobility{Version: OriginalUnitMobilityVersion, Movement: NativeMoveAir | NativeMoveLand, Sizes: NativeSizeSmall}
	raw, hash, err = CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	first.Units[0].Mobility.Movement = 0
	second, err := CompileRuntime(raw, hash)
	if err != nil || second.Units[0].Mobility.Movement != NativeMoveAir|NativeMoveLand {
		t.Fatal("native mobility cache pointer escaped ownership")
	}
}
