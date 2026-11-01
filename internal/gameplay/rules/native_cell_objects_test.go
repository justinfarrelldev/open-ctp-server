package rules

import (
	"bytes"
	"testing"
)

func TestNativeCellObjectsProfileStrictSelectorAndLegacyOmission(t *testing.T) {
	raw, _, err := CanonicalRuntimeDefinitions(RuntimeRules{})
	if err != nil || bytes.Contains(raw, []byte("native_cell_objects_version")) {
		t.Fatal("old pin acquired cell history", err)
	}
	good := []byte(`{"native_cell_objects_version":"` + NativeCellObjectsVersion + `"}`)
	if err := validateNativeCellObjectsJSON(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{[]byte(`{"native_cell_objects_version":null}`), []byte(`{"native_cell_objects_version":""}`), []byte(`{"native_cell_objects_version":"future"}`), []byte(`{"Native_Cell_Objects_Version":"` + NativeCellObjectsVersion + `"}`), append(append([]byte{}, good[:len(good)-1]...), []byte(`,"native_cell_objects_version":"`+NativeCellObjectsVersion+`"}`)...), append(append([]byte{}, good[:len(good)-1]...), []byte(`,"records":[]}`)...)} {
		if err := validateNativeCellObjectsJSON(bad); err == nil {
			t.Fatal("ambiguous native profile", string(bad))
		}
	}
	if err := validateNativeCellObjectsRuntime(RuntimeRules{NativeCellObjectsVersion: NativeCellObjectsVersion}); err == nil {
		t.Fatal("selector invented static DB/terrain metadata")
	}
}
