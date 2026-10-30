package rules

import (
	"encoding/json"
	"testing"
)

func TestSharedPopulationVersionAdmissionAndLegacyOmission(t *testing.T) {
	set, err := ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, _ := CanonicalRuntimeDefinitions(runtime)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if _, present := fields["population_version"]; present {
		t.Fatal("legacy acquired population semantics")
	}
	for _, version := range []string{SharedPopulationVersion, "future"} {
		runtime.PopulationVersion = version
		raw, hash, _ := CanonicalRuntimeDefinitions(runtime)
		_, err := CompileRuntime(raw, hash)
		if (err == nil) != (version == SharedPopulationVersion) {
			t.Fatalf("version %q: %v", version, err)
		}
	}
}
