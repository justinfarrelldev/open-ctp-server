package rules

import (
	"bytes"
	"testing"
)

// Cell::CalcMovementType/InsertDBImprovement: OceanRoad is the native
// canal/tunnel flag, not a guessed ID; ordinary Road adds Land only at levels1..3.
func TestNativeConnectivityRawProfileAndClosedAdmission(t *testing.T) {
	db := RetailRules{Terrains: []RetailTerrain{{ID: "water", MovementTypes: []string{"Air", "ShallowWater"}}}, TerrainImprovements: []RetailTerrainImprovement{{ID: "not-named-tunnel", Class: "OceanRoad"}, {ID: "not-named-road", Class: "Road", Level: 2}}}
	p := ProjectRetailRuntime(db).NativeConnectivity
	if p == nil || p.Version != OriginalNativeConnectivityVersion || len(p.Terrains) != 1 || p.Terrains[0].Movement != NativeMoveAir|NativeMoveShallowWater || !p.Improvements[0].CanalTunnel || !p.Improvements[1].AddsLand {
		t.Fatalf("raw profile %+v", p)
	}
	rt := RuntimeRules{NativeConnectivity: p, Movement: RuntimeMovement{Terrains: []RuntimeTerrain{{ID: "water"}}}, TerrainImprovements: []RuntimeTerrainImprovementDefinition{{ID: "not-named-tunnel"}, {ID: "not-named-road"}}}
	if err := ValidateNativeConnectivity(rt); err != nil {
		t.Fatal(err)
	}
	p.Terrains[0].Movement |= 1 << 20
	if err := ValidateNativeConnectivity(rt); err == nil {
		t.Fatal("reserved bit admitted")
	}
	p.Terrains[0].Movement = NativeMoveSea
	p.Improvements = p.Improvements[:1]
	if err := ValidateNativeConnectivity(rt); err == nil {
		t.Fatal("incomplete improvement closure admitted")
	}
	db.Terrains[0].MovementTypes = []string{"extension"}
	if ProjectRetailRuntime(db).NativeConnectivity != nil {
		t.Fatal("extension certified through lossy domain")
	}
	raw, _, err := CanonicalRuntimeDefinitions(RuntimeRules{})
	if err != nil || bytes.Contains(raw, []byte("native_connectivity")) {
		t.Fatal("legacy acquired metadata", err)
	}
}

func TestNativeConnectivityCellUsesExactCompletedImprovementFacts(t *testing.T) {
	p := &RuntimeNativeConnectivity{Version: OriginalNativeConnectivityVersion, Terrains: []NativeConnectivityTerrain{{ID: "sea", Movement: NativeMoveSea | NativeMoveAir}}, Improvements: []NativeConnectivityImprovement{{ID: "T", AddsLand: true, CanalTunnel: true}}}
	prepared, err := PrepareNativeConnectivity(p)
	if err != nil {
		t.Fatal(err)
	}
	cell, known := prepared.Cell("sea", []string{"T"})
	if !known || cell.Movement != NativeMoveSea|NativeMoveAir|NativeMoveLand || !cell.CanalTunnel {
		t.Fatalf("cell %+v/%v", cell, known)
	}
	if _, known := prepared.Cell("sea", []string{"missing"}); known {
		t.Fatal("unknown overlay became no tunnel")
	}
	p.Terrains[0].Movement = 0
	again, known := prepared.Cell("sea", nil)
	if !known || again.Movement != NativeMoveSea|NativeMoveAir {
		t.Fatal("prepared lookup aliases profile")
	}
}
