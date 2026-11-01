package rules

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNativeUnitResetClosedIndependentOptionalProfile(t *testing.T) {
	for _, raw := range []string{
		`{"native_unit_reset_version":null}`,
		`{"native_unit_reset_version":"future"}`,
		`{"native_unit_reset_version":"` + NativeUnitResetVersion + `","native_unit_reset_version":"` + NativeUnitResetVersion + `"}`,
		`{"Native_Unit_Reset_Version":"` + NativeUnitResetVersion + `"}`,
		`{"records":[],"native_unit_reset_version":"` + NativeUnitResetVersion + `"}`,
	} {
		if err := validateNativeUnitResetJSON([]byte(raw)); err == nil {
			t.Fatal("ambiguous/unprojected reset selector admitted", raw)
		}
	}
	if err := validateNativeUnitResetJSON([]byte(`{"native_unit_reset_version":"` + NativeUnitResetVersion + `"}`)); err != nil {
		t.Fatal(err)
	}
	if err := validateNativeUnitResetRuntime(RuntimeRules{NativeUnitResetVersion: NativeUnitResetVersion}); err == nil {
		t.Fatal("reset without exact movement admitted")
	}
	if err := validateNativeUnitResetRuntime(RuntimeRules{NativeUnitResetVersion: NativeUnitResetVersion, NativeUnitMovementVersion: NativeUnitMovementVersion}); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(RuntimeRules{})
	if err != nil || strings.Contains(string(raw), "native_unit_reset_version") {
		t.Fatal("legacy rules gained reset selector", err)
	}
}
