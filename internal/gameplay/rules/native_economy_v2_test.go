package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeEconomyV2SourcePlayerCoefficientsPreserveV1Schema(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("set original installation")
	}
	directory := filepath.Join(root, "ctp2_data", "default", "gamedata")
	database, err := LoadRetailRulesFromDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(database)
	v1, err := ImportNativeEconomy(directory, runtime)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(v1)
	v2, err := ImportNativeEconomyV2(directory, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if v2.Version != NativeEconomyVersionV2 || v1.Version != NativeEconomyVersion {
		t.Fatal("native v2 silently upgraded old opt-in")
	}
	if v2.Governments[0].Values["HomeDefeatCoef"] != 1 || v2.Governments[0].Values["HomeDefeatDecay"] != .5 {
		t.Fatalf("literal original anarchy raw coefficients: %+v", v2.Governments[0].Values)
	}
	if _, present := v1.Governments[0].Values["HomeDefeatCoef"]; present {
		t.Fatal("v2 required coefficient appeared in v1 schema")
	}
	after, _ := json.Marshal(v1)
	if string(before) != string(after) {
		t.Fatal("v2 import mutated v1")
	}
	for _, missing := range []string{"HomeDefeatCoef", "HomeDefeatDecay", "OverseasDefeatCoef", "OverseasDefeatDecay"} {
		copy := cloneRuntime(RuntimeRules{NativeEconomy: v2})
		delete(copy.NativeEconomy.Governments[0].Values, missing)
		runtime.NativeEconomy = copy.NativeEconomy
		for n := range runtime.StartingAdvances.Difficulties {
			runtime.StartingAdvances.Difficulties[n].Effects.ControllerPolicy = ControllerNeutralDifficultyV1
		}
		if ValidateNativeEconomy(runtime) == nil {
			t.Fatal("missing v2 raw coefficient admitted", missing)
		}
	}
}
