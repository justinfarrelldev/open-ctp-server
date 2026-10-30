package rules

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Source: terrainutil_GetTerrainEffect selects first matching TerrainEffect,
// otherwise Effect. GetBestRoad uses absolute optional MoveCost and LAST ties;
// TerrainImprovementRecord.h gives Road=2. These are not legacy projection data.
func TestNativePublicWorksPreservesTerrainEffectsDefaultsAndSourceOrder(t *testing.T) {
	raw, err := ParseRetailRawRecords("tileimp.txt", []byte(`TILEIMP_Z {
 Class:Road
 TerrainEffect {
 Terrain TERRAIN_PLAINS
 BonusFood 3
 MoveCost 35
 ProductionCost 40
 ProductionTime 2
 }
 TerrainEffect {
 Terrain TERRAIN_DESERT
 BonusFood 9
 MoveCost 0
 ProductionCost 0
 ProductionTime 0
 }
 Effect {
 BonusGold 7
 }
}
TILEIMP_A {
 Class:Farm
 TerrainEffect {
 Terrain TERRAIN_PLAINS
 BonusFood 11
 ProductionCost 12
 ProductionTime 1
 }
}
`), RetailCatalog{Kind: "terrain_improvement", Prefixes: []string{"TILEIMP_"}})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ImportNativePublicWorks(raw)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Version != NativePublicWorksVersion || len(profile.Records) != 2 || profile.Records[0].ID != "TILEIMP_Z" || profile.Records[0].Class != 2 || profile.Records[1].ID != "TILEIMP_A" {
		t.Fatal("source order/class lost", profile)
	}
	plains, known := profile.Effect("TILEIMP_Z", "TERRAIN_PLAINS")
	if !known || plains.Food != 3 || plains.MovementCost == nil || *plains.MovementCost != 35 || plains.Cost != 40 || plains.Turns != 2 {
		t.Fatal("first terrain effect", plains, known)
	}
	desert, known := profile.Effect("TILEIMP_Z", "TERRAIN_DESERT")
	if !known || desert.Food != 9 || desert.MovementCost == nil || *desert.MovementCost != 0 || desert.Cost != 0 || desert.Turns != 0 {
		t.Fatal("zero fields replaced by guessed positive defaults", desert, known)
	}
	fallback, known := profile.Effect("TILEIMP_Z", "TERRAIN_GRASSLAND")
	if !known || fallback.Gold != 7 || fallback.MovementCost != nil || fallback.Cost != 0 || fallback.Turns != 0 {
		t.Fatal("actual generic Effect fallback/defaults", fallback, known)
	}
	*plains.MovementCost = 999
	again, _ := profile.Effect("TILEIMP_Z", "TERRAIN_PLAINS")
	if *again.MovementCost != 35 {
		t.Fatal("returned coefficient aliases profile")
	}
	copyRaw, _ := json.Marshal(profile)
	var restored RuntimeNativePublicWorks
	if err := json.Unmarshal(copyRaw, &restored); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativePublicWorks(&restored); err != nil {
		t.Fatal(err)
	}
}

func TestNativePublicWorksImportsActualObsolescenceAndRejectsUnknownFlags(t *testing.T) {
	records, err := ParseRetailRawRecords("tileimp.txt", []byte("TILEIMP_A {\nClass:Road\nTerrainEffect {\nTerrain TERRAIN_PLAINS\nObsoleteAdvance ADVANCE_A\nObsoleteAdvance ADVANCE_B\n}\n}\n"), RetailCatalog{Kind: "terrain_improvement", Prefixes: []string{"TILEIMP_"}})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ImportNativePublicWorks(records)
	if err != nil {
		t.Fatal(err)
	}
	if got := profile.Records[0].Effects[0].ObsoleteAdvances; len(got) != 2 || got[0] != "ADVANCE_A" || got[1] != "ADVANCE_B" {
		t.Fatal("source obsolete restriction lost", got)
	}
	profile.Records[0].Flags = []string{"imaginary-permission"}
	if err := ValidateNativePublicWorks(profile); err == nil {
		t.Fatal("unknown record behavior accepted")
	}
	profile.Records[0].Flags = []string{}
	profile.Records[0].Effects[0].Flags = []string{"imaginary-effect"}
	if err := ValidateNativePublicWorks(profile); err == nil {
		t.Fatal("unknown effect behavior accepted")
	}
}

func TestNativePublicWorksRuntimeClosureAndLegacyOmission(t *testing.T) {
	legacy, _, err := CanonicalRuntimeDefinitions(RuntimeRules{})
	if err != nil || bytes.Contains(legacy, []byte("native_public_works")) {
		t.Fatal("legacy acquired native policy", err)
	}
	profile := &RuntimeNativePublicWorks{Version: NativePublicWorksVersion, SourceHash: "0000000000000000000000000000000000000000000000000000000000000000", Records: []NativePublicWorksRecord{{ID: "TILEIMP_A", Class: 1, CantBuildOn: []string{}, CanSee: []string{}, Flags: []string{}, Effects: []NativePublicWorksEffect{{Terrains: []string{"TERRAIN_PLAINS"}, Flags: []string{}, ObsoleteAdvances: []string{}, EnableAdvance: "ADVANCE_A"}}}}}
	runtime := RuntimeRules{NativePublicWorks: profile, TerrainImprovements: []RuntimeTerrainImprovementDefinition{{ID: "TILEIMP_A"}}, Movement: RuntimeMovement{Terrains: []RuntimeTerrain{{ID: "TERRAIN_PLAINS"}}}, Advances: []RuntimeAdvanceDefinition{{ID: "ADVANCE_A"}}}
	if err := ValidateNativePublicWorksRuntime(runtime); err != nil {
		t.Fatal(err)
	}
	runtime.Movement.Terrains = nil
	if err := ValidateNativePublicWorksRuntime(runtime); err == nil {
		t.Fatal("unknown terrain reference admitted")
	}
	runtime.Movement.Terrains = []RuntimeTerrain{{ID: "TERRAIN_PLAINS"}}
	runtime.Advances = nil
	if err := ValidateNativePublicWorksRuntime(runtime); err == nil {
		t.Fatal("unknown advance reference admitted")
	}
	runtime.Advances = []RuntimeAdvanceDefinition{{ID: "ADVANCE_A"}}
	runtime.TerrainImprovements = append(runtime.TerrainImprovements, RuntimeTerrainImprovementDefinition{ID: "TILEIMP_B"})
	if err := ValidateNativePublicWorksRuntime(runtime); err == nil {
		t.Fatal("partial native catalog treated as complete")
	}
}

func TestNativePublicWorksClosedWirePreservesOptionalGetterAbsence(t *testing.T) {
	profile := RuntimeNativePublicWorks{Version: NativePublicWorksVersion, SourceHash: "0000000000000000000000000000000000000000000000000000000000000000", Records: []NativePublicWorksRecord{{ID: "TILEIMP_A", Class: 1, CantBuildOn: []string{}, CanSee: []string{}, Flags: []string{}, Effects: []NativePublicWorksEffect{{Terrains: []string{"TERRAIN_PLAINS"}, Flags: []string{}, ObsoleteAdvances: []string{}}}}}}
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []struct {
		name       string
		raw        []byte
		makeTarget func() any
	}{
		{"profile", raw, func() any { return new(RuntimeNativePublicWorks) }},
		{"record", func() []byte { b, _ := json.Marshal(profile.Records[0]); return b }(), func() any { return new(NativePublicWorksRecord) }},
		{"effect", func() []byte { b, _ := json.Marshal(profile.Records[0].Effects[0]); return b }(), func() any { return new(NativePublicWorksEffect) }},
	} {
		if err := json.Unmarshal(scope.raw, scope.makeTarget()); err != nil {
			t.Fatal("valid optional omission", scope.name, err)
		}
		for _, attack := range [][]byte{
			append([]byte(`{"unknown":true,`), scope.raw[1:]...),
			append([]byte(`{"unknown":null,`), scope.raw[1:]...),
			[]byte(`{}`),
			[]byte(`null`),
			bytes.Replace(scope.raw, []byte(`"flags":[]`), []byte(`"flags":null`), 1),
		} {
			// The profile has no flags member; avoid a duplicate unchanged witness.
			if bytes.Equal(attack, scope.raw) {
				continue
			}
			if err := json.Unmarshal(attack, scope.makeTarget()); err == nil {
				t.Fatal("open/missing/null wire accepted", scope.name, string(attack))
			}
		}
	}
}

func TestNativePublicWorksRejectsAmbiguousOrUnknownBehavior(t *testing.T) {
	for _, body := range []string{
		"Class:Magic\n",
		"Class:Road\nTerrainEffect {\nTerrain TERRAIN_PLAINS\nMoveCost 1\nMoveCost 2\n}\n",
		"Class:Road\nTerrainEffect {\nTerrain TERRAIN_PLAINS\nUnknownYield 10\n}\n",
	} {
		raw, err := ParseRetailRawRecords("tileimp.txt", []byte("TILEIMP_A {\n"+body+"}\n"), RetailCatalog{Kind: "terrain_improvement", Prefixes: []string{"TILEIMP_"}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ImportNativePublicWorks(raw); err == nil {
			t.Fatal("ambiguous/unknown native behavior admitted", body)
		}
	}
}
