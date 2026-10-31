package rules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNativeWorldEcologyImportsActualOrderedSourceProbabilities(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected installation required")
	}
	dir := filepath.Join(root, "ctp2_data", "default", "gamedata")
	db, err := LoadRetailRulesFromDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(db)
	profile, err := ImportNativeEconomicPipeline(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	p := profile.WorldEcology
	if p == nil || p.Version != NativeWorldEcologyVersion || len(p.Meridians) != 6 || len(p.Ozone) != 7 || len(p.Warming) != 19 {
		t.Fatalf("world ecology source shape/order absent: %+v", p)
	}
	// Const integer*0.01f rounds infloat32; UV/GW probabilities aredouble*0.01f.
	if p.Meridians[0] != 0.04999999701976776 || p.Ozone[0].Probability != 0.14999999664723873 || p.Ozone[3].Probability != -0.04999999888241291 || p.NextToOceanBonus != .25 || p.Warming[0].Probability != 0.24999999441206455 || p.Warming[0].From != "TERRAIN_DESERT" || p.Warming[0].To != "TERRAIN_PLAINS" || p.Warming[1].To != "TERRAIN_JUNGLE" || p.Warming[2].To != "TERRAIN_PLAINS" {
		t.Fatalf("sourcefloat boundaries/encounterorder changed: %+v", p)
	}
	if p.FloodCoastChance != .5 || p.RiverLength != 15 || p.RiverCellWidth != 5 || p.RiverCellHeight != 5 {
		t.Fatalf("world source constants changed: %+v", p)
	}
	old, err := ImportNativeEconomyV2(dir, runtime)
	if err != nil || old.WorldEcology != nil {
		t.Fatal("legacyv2 silently imports worldecology", err)
	}
}
