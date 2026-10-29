package rules

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCityDefenseProfilesAreStrictOwnedPinsAndPreserveLegacyBytes(t *testing.T) {
	runtime := settlementRuntimeFixture()
	old, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(old, []byte(`"original_defense"`)) {
		t.Fatal("legacy nil defense profile serialized")
	}
	runtime.Production = append(runtime.Production, RuntimeProduction{ID: "WALL", Kind: "building", OriginalDefense: &RuntimeBuildingDefense{Version: OriginalCityDefenseVersion, SourceIndex: 1, DefendersPercent: 0.125}})
	runtime.Governments = []RuntimeGovernmentDefinition{{ID: "G", DefenseCoef: 1.5, OriginalDefense: &RuntimeGovernmentDefense{Version: OriginalCityDefenseVersion}}}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	for index := range first.Production {
		if first.Production[index].OriginalDefense != nil {
			first.Production[index].OriginalDefense.DefendersPercent = 999
		}
	}
	first.Governments[0].OriginalDefense.Version = "changed"
	second, err := CompileRuntime(raw, hash)
	if err != nil || second.Governments[0].OriginalDefense.Version != OriginalCityDefenseVersion {
		t.Fatal("caller corrupted cached native government profile")
	}
	for _, item := range second.Production {
		if item.OriginalDefense != nil && item.OriginalDefense.DefendersPercent != 0.125 {
			t.Fatal("caller corrupted cached native building profile")
		}
	}
	for _, mutate := range []func(*RuntimeRules){func(r *RuntimeRules) { r.Governments[0].OriginalDefense.Version = "future" }, func(r *RuntimeRules) {
		for index := range r.Production {
			if r.Production[index].OriginalDefense != nil {
				r.Production[index].OriginalDefense.SourceIndex = 0
			}
		}
	}, func(r *RuntimeRules) {
		r.Production = append(r.Production, RuntimeProduction{ID: "CLASH", Kind: "building", OriginalDefense: &RuntimeBuildingDefense{Version: OriginalCityDefenseVersion, SourceIndex: 1}})
	}, func(r *RuntimeRules) {
		r.Production = append(r.Production, RuntimeProduction{ID: "WRONG", Kind: "wonder", OriginalDefense: &RuntimeBuildingDefense{Version: OriginalCityDefenseVersion, SourceIndex: 2}})
	}} {
		candidate := cloneRuntime(runtime)
		mutate(&candidate)
		encoded, digest, err := CanonicalRuntimeDefinitions(candidate)
		if err == nil {
			if _, err := CompileRuntime(encoded, digest); err == nil {
				t.Fatal("unsupported defense version/kind/ordinal graph accepted")
			}
		}
	}
}
func TestSelectedNativeCityDefensePinsKeepLiteralWallsAndCommunistCoefficient(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected installation is opt-in and not independently authenticated")
	}
	source, err := LoadRetailRulesFromDirectory(filepath.Join(root, "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(source)
	var walls RuntimeProduction
	for _, item := range runtime.Production {
		if item.Kind == "building" && item.OriginalDefense == nil {
			t.Fatal("selected original building native defense metadata unavailable")
		}
		if item.ID == "IMPROVE_CITY_WALLS" {
			walls = item
		}
	}
	government, known := runtime.Government("GOVERNMENT_COMMUNISM")
	if !known || government.OriginalDefense == nil || government.DefenseCoef != 1.25 || walls.OriginalDefense == nil || walls.OriginalDefense.DefendersPercent != 15 {
		t.Fatal("selected literal wall15/government1.25 native data changed")
	}
	bonus, known, err := OriginalCityDefenderBonus(government, []RuntimeProduction{walls})
	if err != nil || !known || bonus != 18.75 {
		t.Fatal("selected native wall coefficient bonus should be18.75, not a rounded percent")
	}
}
