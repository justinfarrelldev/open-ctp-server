package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Literal source: Pop/CitySize schemas, PlayHap level arithmetic, governor
// strict specialist DB index and source first-tie order. No seed draws.
func nativeEconomyTestProfile() *RuntimeNativeEconomy {
	return &RuntimeNativeEconomy{Version: NativeEconomyVersion, Geometry: NativeEconomyGeometry, ModPolicy: NativeEconomyDefaultMod,
		Constants:   NativeEconomyConstants{BaseWorkday: 1, UnitWorkday: .15, BaseWages: 4, UnitWages: 1, BaseRations: 12, UnitRations: 3, RiotLevel: 73, VeryHappyThreshold: 85, MaxAbsoluteGrowthRate: 2500, FranchiseEffect: .1, BioInfectionProductionCoef: .2, ClericConversionFactor: .2, TelevangelistConversionFactor: .3},
		Pops:        []NativeEconomyPop{{ID: "ENT", EnableAdvance: "", Happiness: 2}, {ID: "FARM", Food: 30}, {ID: "TIE", Food: 30}, {ID: "LABOR", Production: 30}, {ID: "MERCH", Commerce: 20}, {ID: "SCI", Science: 30}},
		Sizes:       []NativeEconomyCitySize{{ID: "ZERO", Population: 0, MaxWorkers: 0, GrowthRate: 75, MinGrowthRate: 2500, MaxSurplusFood: 250, BaseOvercrowding: 4, BaseMaxPop: 18}, {ID: "ONE", Population: 6, SquaredRadius: 2, IntRadius: 1, MaxWorkers: 6, GrowthRate: 75, MinGrowthRate: 2500, MaxSurplusFood: 250, BaseOvercrowding: 4, BaseMaxPop: 18, VisionRadius: 1.414}},
		Governments: []NativeEconomyGovernment{}, Buildings: []NativeEconomyAsset{}, Wonders: []NativeEconomyAsset{}}
}
func TestNativeEconomyClosedVersionAdmissionAndOwnedOrderedTables(t *testing.T) {
	set, _ := ServerOwnedSyntheticRuleset()
	runtime, err := CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeEconomy = nativeEconomyTestProfile()
	runtime.Governments = []RuntimeGovernmentDefinition{{ID: "GOV_NATIVE"}}
	values := map[string]float64{}
	for _, field := range NativeEconomyGovernmentFields() {
		values[field] = 0
	}
	values["FoodCoef"] = 1
	runtime.NativeEconomy.Governments = []NativeEconomyGovernment{{ID: "GOV_NATIVE", Values: values}}
	production := []RuntimeProduction{}
	for _, def := range runtime.Production {
		if def.Kind != "building" && def.Kind != "wonder" {
			production = append(production, def)
		}
	}
	runtime.Production = production
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	if compiled.NativeEconomy.Pops[1].ID != "FARM" || compiled.NativeEconomy.Pops[2].ID != "TIE" {
		t.Fatal("native DB order lexically sorted")
	}
	compiled.NativeEconomy.Pops[1].Food = 999
	compiled.NativeEconomy.Governments[0].Values["FoodCoef"] = 99
	again, err := CompileRuntime(raw, hash)
	if err != nil || again.NativeEconomy.Pops[1].Food != 30 || again.NativeEconomy.Governments[0].Values["FoodCoef"] != 1 {
		t.Fatal("native metadata aliases compiled cache", err)
	}
	profile, _ := json.Marshal(runtime.NativeEconomy)
	for _, bad := range []string{strings.Replace(string(profile), `"base_workday":1`, `"base_workday":null`, 1), strings.Replace(string(profile), `"base_workday":1`, `"base_workday":1,"base_workday":1`, 1), strings.Replace(string(profile), `"version":"`+NativeEconomyVersion+`"`, `"version":"future"`, 1), strings.Replace(string(profile), `"base_workday":1`, `"unrecognized":1`, 1)} {
		var result RuntimeNativeEconomy
		if json.Unmarshal([]byte(bad), &result) == nil {
			t.Fatal("malformed native profile admitted", bad)
		}
	}
	runtime.NativeEconomy.Pops[1].EnableAdvance = "missing"
	raw, hash, _ = CanonicalRuntimeDefinitions(runtime)
	if _, err := CompileRuntime(raw, hash); err == nil {
		t.Fatal("missing Pop advance reference admitted")
	}
}

func TestNativeEconomyOriginalInstallationCompleteImport(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("select read-only original installation")
	}
	directory := filepath.Join(root, "ctp2_data", "default", "gamedata")
	db, err := LoadRetailRulesFromDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(db)
	profile, err := ImportNativeEconomy(directory, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if len(profile.Pops) != 5 || len(profile.Sizes) != 7 || profile.Pops[0].ID != "POP_ENTERTAINER" || profile.Pops[1].Food != 30 || profile.Constants.BaseRations != 12 || profile.Sizes[1].MaxWorkers != 6 || profile.Sizes[2].SquaredRadius != 5 {
		t.Fatalf("literal original source values: %+v", profile)
	}
	if len(profile.Governments) != len(runtime.Governments) || len(profile.Buildings) != len(db.Buildings) || len(profile.Wonders) != len(db.Wonders) {
		t.Fatal("native economic reference table incomplete")
	}
	runtime.NativeEconomy = profile
	// New profile requires controller-neutral difficulty rather than hidden AI rank.
	if d := runtime.DifficultyEffects(); d != nil {
		d.ControllerPolicy = ControllerNeutralDifficultyV1
	}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err != nil {
		t.Fatal(err)
	}
}
