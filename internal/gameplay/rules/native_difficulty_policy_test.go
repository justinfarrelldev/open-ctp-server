package rules

import (
	"encoding/json"
	"testing"
)

func TestCompileNativeDifficultyPolicyDistinguishesExplicitZeroAndUnknownMaxSameTiles(t *testing.T) {
	for _, raw := range []string{"CITY_HEAL_RATE 1", "MAX_SAME_TILES\n4", "MAX_SAME_TILES -1", "MAX_SAME_TILES 2147483648", "MAX_SAME_TILES 4.5", "MAX_SAME_TILES 4 extra", "MAX_SAME_TILES 1\nMAX_SAME_TILES 2"} {
		if _, err := CompileNativeDifficultyPolicy([]byte(raw)); err == nil {
			t.Errorf("admitted unknown/ambiguous source cap %q", raw)
		}
	}
	p, err := CompileNativeDifficultyPolicy([]byte("MAX_SAME_TILES 0 # explicit zero is known"))
	if err != nil || p == nil || p.MaxSameTiles != 0 {
		t.Fatalf("lost explicitly zero source cap: %+v (%v)", p, err)
	}
}

func TestNativeNoCheatJSONSelectionRejectsAmbiguousAndDiscardedPolicy(t *testing.T) {
	const key = `"native_difficulty_policy":`
	const selected = `{"version":"ctp2-native-no-cheat-difficulty-v1","max_same_tiles":0}`
	for _, bad := range []string{
		key + `null`, key + `{"version":"ctp2-native-no-cheat-difficulty-v1"}`,
		key + `{"version":"unsupported","max_same_tiles":4}`,
		key + selected + `,` + key + selected,
		`"NATIVE_DIFFICULTY_POLICY":` + selected,
		key + selected + `,"records":[]`,
	} {
		if err := validateRuntimePolicyProfilesJSON([]byte(`{` + bad + `}`)); err == nil {
			t.Errorf("admitted bad policy %s", bad)
		}
	}
	if err := validateRuntimePolicyProfilesJSON([]byte(`{"records":[]}`)); err != nil {
		t.Fatal("legacy records omitted native profile and must stay permitted", err)
	}
	var p RuntimeNativeDifficultyPolicy
	if err := json.Unmarshal([]byte(selected), &p); err != nil || p.MaxSameTiles != 0 || p.Version != NativeNoCheatDifficultyVersion {
		t.Fatalf("lost zero policy cap: %+v (%v)", p, err)
	}
}
