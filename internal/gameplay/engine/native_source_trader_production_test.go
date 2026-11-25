package engine

import "testing"

func TestNativeFundedTraderHasTwoZeroEventsButNoCreatedArmy(t *testing.T) {
	birth := NativeSourceUnitBuild{CreateSerial: 8, UnitID: "trader", ZeroSerials: [2]uint64{9, 10}}
	if !nativeSourceCompletedUnitBirthValid(&birth, true, 11) {
		t.Fatal("off-map TraderUnit completion was rejected")
	}
	if nativeSourceCompletedUnitBirthValid(&birth, false, 11) {
		t.Fatal("ordinary unit skipped its CreatedArmy callback")
	}
	birth.ArmyID, birth.CreatedArmySerial = "invented-army", 9
	birth.ZeroSerials = [2]uint64{10, 11}
	if nativeSourceCompletedUnitBirthValid(&birth, true, 12) {
		t.Fatal("trader was accepted with an invented army and callback")
	}
	if !nativeSourceCompletedUnitBirthValid(&birth, false, 12) {
		t.Fatal("valid ordinary unit completion no longer works")
	}
}
