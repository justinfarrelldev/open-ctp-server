package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestLegacyPermissionImprovementsUseDeclaredDefinitionNotMissingNativeEffects(t *testing.T) {
	rt := rules.RuntimeRules{NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: "water", Movement: rules.NativeMoveSea}}, Improvements: []rules.NativeConnectivityImprovement{{ID: "T", AddsLand: true, CanalTunnel: true}}}, TerrainImprovements: []rules.RuntimeTerrainImprovementDefinition{{ID: "T", BuildTurns: 1, PublicWorksCost: 2}}}
	prepared, err := rules.PrepareNativeConnectivity(rt.NativeConnectivity)
	if err != nil {
		t.Fatal(err)
	}
	tile := Tile{ID: "tile", Terrain: "water"}
	state := State{Overlays: []TileOverlay{{ID: "built", TileID: tile.ID, Kind: "improvement", ImprovementID: "T"}}}
	if _, err := sourceCurrentPermissionImprovements(state, nil, prepared, tile, false); err == nil {
		t.Fatal("missing runtime admitted permission facts")
	}
	if _, err := sourceCurrentPermissionImprovements(state, &rt, nil, tile, false); err == nil {
		t.Fatal("missing connectivity preparation admitted facts")
	}
	ids, err := sourceCurrentPermissionImprovements(state, &rt, prepared, tile, false)
	if err != nil || len(ids) != 1 || ids[0] != "T" {
		t.Fatal("explicit legacy topology required unselected native PW", ids, err)
	}
	rt.TerrainImprovements[0].AllowedTerrains = []string{"land"}
	ids, err = sourceCurrentPermissionImprovements(state, &rt, prepared, tile, false)
	if err != nil || len(ids) != 0 {
		t.Fatal("legacy terrain applicability ignored", ids, err)
	}
	rt.TerrainImprovements[0].AllowedTerrains = nil
	state.Overlays[0].Remaining = 1
	ids, err = sourceCurrentPermissionImprovements(state, &rt, prepared, tile, false)
	if err != nil || len(ids) != 0 {
		t.Fatal("unfinished tunnel granted permission")
	}
	state.Overlays[0].Remaining = 0
	rt.NativePublicWorks = &rules.RuntimeNativePublicWorks{}
	if _, err := sourceCurrentPermissionImprovements(state, &rt, prepared, tile, false); err == nil {
		t.Fatal("selected missing native effect borrowed legacy definition")
	}
	rt.NativePublicWorks = nil
	rt.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	if _, err := sourceCurrentPermissionImprovements(state, &rt, prepared, tile, false); err == nil {
		t.Fatal("source-native lifecycle borrowed unselected legacy effect")
	}
	rt.NativeTurnLifecycleVersion = ""
	rt.NativeEconomy = &rules.RuntimeNativeEconomy{}
	if _, err := sourceCurrentPermissionImprovements(state, &rt, prepared, tile, false); err == nil {
		t.Fatal("native economic profile borrowed legacy permission effects")
	}
	rt.NativeEconomy = nil
	rt.TerrainImprovements = nil
	if _, err := sourceCurrentPermissionImprovements(state, &rt, prepared, tile, false); err == nil {
		t.Fatal("unknown legacy improvement granted permission")
	}
}
