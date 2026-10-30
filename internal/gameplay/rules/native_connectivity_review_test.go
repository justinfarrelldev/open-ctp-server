package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeConnectivityRejectsMissingNullDuplicateUnknownFields(t *testing.T) {
	for _, raw := range []string{
		`{"version":"ctp2-2003-native-connectivity-v1","terrains":[{"id":"sea"}],"improvements":[]}`,
		`{"version":"ctp2-2003-native-connectivity-v1","terrains":[{"id":"sea","movement":2}],"improvements":[{"id":"T","adds_land":true}]}`,
		`{"version":"ctp2-2003-native-connectivity-v1","terrains":null,"improvements":[]}`,
		`{"version":"ctp2-2003-native-connectivity-v1","version":"ctp2-2003-native-connectivity-v1","terrains":[],"improvements":[]}`,
		`{"version":"ctp2-2003-native-connectivity-v1","terrains":[],"improvements":[],"unknown":0}`,
	} {
		var p RuntimeNativeConnectivity
		if err := json.Unmarshal([]byte(raw), &p); err == nil {
			t.Fatalf("missing explicit knowledge admitted: %s", raw)
		}
	}
}
func TestSelectedNativeConnectivityRawOceanRoadAndTerrainMasks(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected original-schema content pin, not vendor authentication")
	}
	db, err := LoadRetailRulesFromDirectory(filepath.Join(root, "ctp2_data/default/gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	rt := ProjectRetailRuntime(db)
	if rt.NativeConnectivity == nil {
		t.Fatal("selected raw profile unavailable")
	}
	if err := ValidateNativeConnectivity(rt); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, i := range rt.NativeConnectivity.Improvements {
		if i.ID == "TILEIMP_UNDERSEA_TUNNEL" {
			found = true
			if !i.AddsLand || !i.CanalTunnel {
				t.Fatal("literal raw OceanRoad tunnel flags", i)
			}
		}
	}
	if !found {
		t.Fatal("selected tunnel not found")
	}
	for _, v := range rt.NativeConnectivity.Terrains {
		if v.ID == "TERRAIN_WATER_SHALLOW" && v.Movement != NativeMoveSea|NativeMoveShallowWater|NativeMoveAir {
			t.Fatal("literal native shallow mask", v)
		}
	}
}
