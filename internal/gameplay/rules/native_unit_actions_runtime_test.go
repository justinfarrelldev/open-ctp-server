package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestNativeUnitActionsExplicitRuntimeProjectionAndOwnedCache(t *testing.T) {
	db := RetailRules{Units: []RetailUnit{{ID: "UNIT_TEST", MovementTypes: []string{"Land"}, MaxMovePoints: 100, MaxHP: 10, ShieldCost: 10}}}
	runtime, err := ProjectRetailRuntimeWithNativeUnitActions(db, []byte(`UNIT_TEST { CauseUnhappiness {Chance 0 Timer 0 Amount -3} }`))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.Units[0].NativeActions == nil {
		t.Fatal("explicit source action values missing")
	}
	runtime.Starter = RuntimeStarter{Domain: "land", Movement: 100, Health: 10}
	runtime.Movement = RuntimeMovement{}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	compiled.Units[0].NativeActions.Blocks[0].Floats["Chance"] = NativeActionFloat{Value: 99}
	again, err := CompileRuntime(raw, hash)
	if err != nil || again.Units[0].NativeActions.Blocks[0].Floats["Chance"].Value != 0 {
		t.Fatal("native action coefficient map escaped shared cache", err)
	}
	legacy := ProjectRetailRuntime(db)
	legacy.Starter = runtime.Starter
	legacy.Movement = RuntimeMovement{}
	old, _, err := CanonicalRuntimeDefinitions(legacy)
	if err != nil || bytes.Contains(old, []byte("native_actions")) {
		t.Fatal("ordinary import silently enabled new effects", err)
	}
}
func TestNativeUnitActionsRuntimeRejectsNullUnknownOrBorrowedProfile(t *testing.T) {
	db := RetailRules{Units: []RetailUnit{{ID: "UNIT_TEST", MovementTypes: []string{"Land"}, MaxMovePoints: 100, MaxHP: 10, ShieldCost: 10}}}
	runtime, err := ProjectRetailRuntimeWithNativeUnitActions(db, []byte(`UNIT_TEST {CauseUnhappiness {Chance 0 Timer 0 Amount 0}}`))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Starter = RuntimeStarter{Domain: "land", Movement: 100, Health: 10}
	runtime.Movement = RuntimeMovement{}
	for _, name := range []string{"version", "unit", "default"} {
		copy := cloneRuntime(runtime)
		switch name {
		case "version":
			copy.Units[0].NativeActions.Version = "future"
		case "unit":
			copy.Units[0].NativeActions.UnitID = "UNIT_OTHER"
		case "default":
			copy.Units[0].NativeActions.Blocks[0].Floats["Chance"] = NativeActionFloat{Value: 1, Defaulted: true}
		}
		raw, hash, err := CanonicalRuntimeDefinitions(copy)
		if err == nil {
			_, err = CompileRuntime(raw, hash)
		}
		if err == nil {
			t.Fatal("borrowed/fabricated native source profile admitted", name)
		}
	}
}

func TestNativeUnitActionsRawRuntimeRejectsNullDuplicateAndUnknownMetadata(t *testing.T) {
	db := RetailRules{Units: []RetailUnit{{ID: "UNIT_TEST", MovementTypes: []string{"Land"}, MaxMovePoints: 100, MaxHP: 10, ShieldCost: 10}}}
	runtime, err := ProjectRetailRuntimeWithNativeUnitActions(db, []byte(`UNIT_TEST {CauseUnhappiness {Chance 0 Timer 0 Amount 0}}`))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Starter = RuntimeStarter{Domain: "land", Movement: 100, Health: 10}
	runtime.Movement = RuntimeMovement{}
	valid, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"native_actions":{`, `"native_actions":null,"native_actions":{`},
		{`"native_actions":{`, `"native_actions":{"unknown":true,`},
		{`"value":0`, `"value":null`},
		{`"value":0`, `"value":0,"value":0`},
		{`"source_index":0`, `"source_index":null`},
		{`"source_index":0`, `"source_index":0,"source_index":0`},
	} {
		raw := bytes.Replace(valid, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(raw, valid) {
			t.Fatal("invalid admission test did not mutate source")
		}
		canonical, err := CanonicalDefinitions(raw)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(canonical)
		if _, err := CompileRuntime(raw, hex.EncodeToString(digest[:])); err == nil {
			t.Fatal("raw closed native action profile admitted null/duplicate/unknown", change)
		}
	}
}
