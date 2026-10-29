package rules

import (
	"bytes"
	"testing"
)

// ArmyData::CharacterizeArmy and CTPAgent::Compute_Squad_Class use independent
// source flags: Underwater is not Standard, ShallowWater is not MovementTypeSea,
// capture defaults true absent CantCaptureCity, and nuclear overrides happen at
// army characterization, not by deleting the public unit's actual source flags.
func TestOriginalUnitClassificationProjectsExactPublicFlags(t *testing.T) {
	source := RetailUnit{ID: "UNIT_TEST", VisionClass: "Underwater", MovementTypes: []string{"ShallowWater"}, Flags: []string{"Civilian", "CantCaptureCity"}, RawFields: []RetailRawField{{Key: "VisionClass", Values: []string{"Underwater"}}, {Key: "NuclearAttack", Fields: []RetailRawField{{Key: "Radius", Values: []string{"1"}}}}}}
	got := projectRetailUnit(source).OriginalClass
	if got == nil || got.Version != OriginalUnitClassVersion || got.VisionStandard || !got.Civilian || got.CanCaptureCity || got.SeaMovement || !got.Nuclear {
		t.Fatalf("source public classification=%+v", got)
	}
	source.RawFields = append(source.RawFields, RetailRawField{Key: "VisionClass", Values: []string{"Standard"}}, RetailRawField{Key: "CanBombard", Values: []string{"Land"}})
	source.MovementTypes = append(source.MovementTypes, "Sea")
	source.Flags = nil
	got = projectRetailUnit(source).OriginalClass
	if !got.VisionStandard || got.Civilian || !got.CanCaptureCity || !got.SeaMovement || !got.CanBombard {
		t.Fatalf("mixed independent source flags lost: %+v", got)
	}
}
func TestOriginalUnitClassificationPreservesLegacyBytesAndRejectsUnknownVersion(t *testing.T) {
	legacy := settlementRuntimeFixture()
	old, oldHash, err := CanonicalRuntimeDefinitions(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(old, []byte("original_class")) {
		t.Fatal("legacy nil classification changed rule pin bytes")
	}
	compiled, err := CompileRuntime(old, oldHash)
	if err != nil || compiled.Units[0].OriginalClass != nil {
		t.Fatal("legacy pin invented original unit flags")
	}
	legacy.Units[0].OriginalClass = &RuntimeUnitClass{Version: "future"}
	raw, hash, err := CanonicalRuntimeDefinitions(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err == nil {
		t.Fatal("unsupported classification schema admitted")
	}
}
func TestOriginalUnitClassificationIsOwnedAcrossRulesCacheReads(t *testing.T) {
	runtime := settlementRuntimeFixture()
	runtime.Units[0].OriginalClass = &RuntimeUnitClass{Version: OriginalUnitClassVersion, VisionStandard: true, CanCaptureCity: true}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	first.Units[0].OriginalClass.VisionStandard = false
	second, err := CompileRuntime(raw, hash)
	if err != nil || !second.Units[0].OriginalClass.VisionStandard {
		t.Fatal("public caller mutation corrupted immutable class pin/cache")
	}
}
