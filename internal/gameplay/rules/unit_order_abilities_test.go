package rules

import (
	"bytes"
	"testing"
)

// ArmyData::UnitValidForOrder is an ordered ELSE-IF, not an OR over flags.
// CanSueFranchise is the documented AI-035 correction mapped to CanSue;
// stale FaithHeal has no released unit capability and is not fabricated.
func TestOriginalUnitOrderAbilitiesPreserveNativePriorityAndSafeFranchiseLawsuit(t *testing.T) {
	unit := projectRetailUnit(RetailUnit{Attack: 0, Flags: []string{"CanEntrench", "CanSue", "SettleWater", "SpaceLaunch"}, Size: "Medium", RawFields: []RetailRawField{{Key: "CreateFranchise"}, {Key: "NuclearAttack"}}})
	if unit.OrderAbilities == nil || unit.OrderAbilities.Version != OriginalUnitOrderAbilitiesVersion {
		t.Fatal("native static order abilities absent")
	}
	for _, tc := range []struct {
		flags []string
		want  bool
	}{{[]string{"CanAttack", "None"}, false}, {[]string{"CanEntrench"}, true}, {[]string{"CanSueFranchise"}, true}, {[]string{"CanSue"}, true}, {[]string{"CanCreateFranchise"}, true}, {[]string{"CanSettle"}, true}, {[]string{"CanNukeCity"}, true}, {[]string{"CanTarget"}, true}, {[]string{"CanBeTransported"}, true}, {[]string{"CanLaunch"}, true}, {[]string{"CanFaithHeal"}, false}, {[]string{"Invalid"}, false}, {nil, false}} {
		got, known, err := OriginalUnitValidForOrder(RuntimeOrderDefinition{UnitPretest: tc.flags}, unit)
		if err != nil || !known || got != tc.want {
			t.Fatalf("native flags%v=%v known%v err%v want%v", tc.flags, got, known, err, tc.want)
		}
	}
	legacy := RuntimeUnitDefinition{}
	for _, tc := range []struct {
		flags       []string
		known, want bool
	}{{[]string{"None"}, true, true}, {[]string{"CanAttack", "None"}, false, false}, {[]string{"CanFaithHeal"}, true, false}, {nil, true, false}} {
		got, known, err := OriginalUnitValidForOrder(RuntimeOrderDefinition{UnitPretest: tc.flags}, legacy)
		if err != nil || known != tc.known || got != tc.want {
			t.Fatal("legacy unknown capability became actual zero/default None")
		}
	}
}
func TestOriginalUnitOrderAbilityProfileLegacyOmissionVersionFlagsAndOwnership(t *testing.T) {
	runtime := settlementRuntimeFixture()
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"order_abilities"`)) {
		t.Fatal("legacy pin gained source capability defaults")
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil || compiled.Units[0].OrderAbilities != nil {
		t.Fatal("old unit flags inferred from role/domain")
	}
	for _, profile := range []*RuntimeUnitOrderAbilities{{Version: "future"}, {Version: OriginalUnitOrderAbilitiesVersion, Pretests: []string{"CanUpgrade"}}, {Version: OriginalUnitOrderAbilitiesVersion, Pretests: []string{"CanSue", "CanSue"}}} {
		runtime.Units[0].OrderAbilities = profile
		raw, hash, err = CanonicalRuntimeDefinitions(runtime)
		if err != nil {
			continue
		}
		if _, err := CompileRuntime(raw, hash); err == nil {
			t.Fatal("unsupported/duplicate native unit ability metadata admitted")
		}
	}
	runtime.Units[0].OrderAbilities = &RuntimeUnitOrderAbilities{Version: OriginalUnitOrderAbilitiesVersion, Pretests: []string{"CanSue", "CanSueFranchise"}}
	raw, hash, err = CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	first.Units[0].OrderAbilities.Pretests[0] = "mutated"
	again, err := CompileRuntime(raw, hash)
	if err != nil || again.Units[0].OrderAbilities.Pretests[0] != "CanSue" {
		t.Fatal("native capability cache slice escaped ownership")
	}
}

// UnitRecord Settle is a native bitset. ArmyData::UnitValidForOrder consumes
// GetSettleLand OR GetSettleWater, NOT movement domains or Mountain-only settle.
func TestOriginalSettleOrderAbilityReadsNativeRawSettleBits(t *testing.T) {
	for _, tc := range []struct {
		bits  []string
		want  bool
		known bool
	}{
		{[]string{"Land", "Mountain"}, true, true}, {[]string{"Water"}, true, true}, {[]string{"Mountain"}, false, true}, {[]string{"Space"}, false, true}, {[]string{"extension"}, false, false},
	} {
		unit := RetailUnit{RawFields: []RetailRawField{{Key: "Settle", Values: tc.bits}}}
		profile := projectOriginalUnitOrderAbilities(unit)
		if (profile != nil) != tc.known {
			t.Fatalf("raw Settle%v profile=%+v", tc.bits, profile)
		}
		if profile != nil && retailContainsString(profile.Pretests, "CanSettle") != tc.want {
			t.Fatalf("raw Settle%v ability=%+v", tc.bits, profile)
		}
	}
}
