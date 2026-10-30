package rules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNativePublicWorksSelectedInstallationImportsEveryTerrainEffect(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("select read-only installation")
	}
	directory := filepath.Join(root, "ctp2_data", "default", "gamedata")
	data, err := os.ReadFile(filepath.Join(directory, "tileimp.txt"))
	if err != nil {
		t.Fatal(err)
	}
	records, err := ParseRetailRawRecords("tileimp.txt", data, RetailCatalog{Kind: "terrain_improvement", Prefixes: []string{"TILEIMP_"}})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ImportNativePublicWorks(records)
	if err != nil {
		t.Fatal(err)
	}
	database, err := LoadRetailRulesFromDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(database)
	runtime.NativePublicWorks = profile
	if err := ValidateNativePublicWorksRuntime(runtime); err != nil {
		t.Fatal(err)
	}
	canonical, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(canonical, hash)
	if err != nil {
		t.Fatal(err)
	}
	first, known := compiled.NativePublicWorks.Effect("TILEIMP_ROAD", "TERRAIN_PLAINS")
	if !known || first.Cost != 60 || first.Turns != 2 || first.MovementCost == nil || *first.MovementCost != 33 {
		t.Fatal("selected literal road effect", first, known)
	}
	hill, known := compiled.NativePublicWorks.Effect("TILEIMP_ROAD", "TERRAIN_HILL")
	if !known || hill.Cost != 200 || hill.Turns != 2 {
		t.Fatal("selected second terrain road effect lost", hill, known)
	}
	for index := range compiled.NativePublicWorks.Records {
		if compiled.NativePublicWorks.Records[index].ID == "TILEIMP_ROAD" {
			*compiled.NativePublicWorks.Records[index].Effects[0].MovementCost = 999
			compiled.NativePublicWorks.Records[index].Effects[0].Terrains[0] = "mutated"
		}
	}
	again, err := CompileRuntime(canonical, hash)
	if err != nil {
		t.Fatal(err)
	}
	fresh, known := again.NativePublicWorks.Effect("TILEIMP_ROAD", "TERRAIN_PLAINS")
	if !known || fresh.MovementCost == nil || *fresh.MovementCost != 33 {
		t.Fatal("returned runtime poisoned prepared rules cache", fresh, known)
	}
	if len(profile.Records) != 39 || profile.Records[0].ID != "TILEIMP_ADVANCED_FARMS" {
		t.Fatal("selected source DB order/count lost", len(profile.Records))
	}
	for n, record := range records {
		if profile.Records[n].ID != record.ID {
			t.Fatal("source order changed")
		}
		effects := record.FieldsByKey("TerrainEffect")
		if len(profile.Records[n].Effects) != len(effects) {
			t.Fatal("terrain effects collapsed", record.ID)
		}
		for j, effect := range effects {
			terrainCount := 0
			for _, field := range effect.Fields {
				if field.Key == "Terrain" {
					terrainCount++
				}
			}
			if len(profile.Records[n].Effects[j].Terrains) != terrainCount {
				t.Fatal("terrain reference closure lost", record.ID)
			}
		}
	}
}
