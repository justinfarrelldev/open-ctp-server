package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestNativeNuclearFlightProfileFreshExplicitSourceClosedAndLegacyOmitted(t *testing.T) {
	runtime := nativePartyBindingRuntime(t)
	runtime.OrderBindingsVersion = ""
	runtime.OrderBindings = nil
	runtime.Orders = []RuntimeOrderDefinition{{ID: "ORDER_MOVE", SourceIndex: 0, Move: 100, UnitPretest: []string{"None"}, TargetPretest: []string{"MovePosition"}}}
	old, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(old, []byte("native_nuclear_attack")) {
		t.Fatal("legacy acquired nuclear flight policy")
	}
	profile, err := CompileNativeNuclearAttackPolicy([]byte("NON_SPACE_FUEL_COST 100\n"))
	if err != nil || profile.NonSpaceFuelCost != 100 {
		t.Fatal(err)
	}
	runtime.NativeNuclearAttack = profile
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{`"native_nuclear_attack":{`, `"native_nuclear_attack":null,"native_nuclear_attack":{`}, {`"non_space_fuel_cost":100`, `"non_space_fuel_cost":null`}, {`"non_space_fuel_cost":100`, `"non_space_fuel_cost":100,"non_space_fuel_cost":100`}, {`"non_space_fuel_cost":100`, `"non_space_fuel_cost":-1`}, {`"native_nuclear_attack":{`, `"native_nuclear_attack":{"caller_success":true,`}} {
		bad := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(raw, bad) {
			t.Fatal("test failed to alter profile")
		}
		canonical, err := CanonicalDefinitions(bad)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(canonical)
		if _, err := CompileRuntime(bad, hex.EncodeToString(digest[:])); err == nil {
			t.Fatal("unsafe nuclear profile admitted", change)
		}
	}
	runtime.Orders[0].Gold = 5
	bad, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(bad, hash); err == nil {
		t.Fatal("nuclear MOVE price borrowed changed executionrecord")
	}
}

func TestNativeNuclearNonSpaceFuelCostClosesAgainstSourceSint32(t *testing.T) {
	if _, err := CompileNativeNuclearAttackPolicy([]byte("NON_SPACE_FUEL_COST .5\n")); err == nil {
		t.Fatal("source ConstDB sint32 fuel debit became fractional/truncated mechanics")
	}
}
