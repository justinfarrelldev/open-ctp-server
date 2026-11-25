package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

// Cell::InsertDBImprovement OceanRoad/ TerrImproveData::Complete: a zero-yield
// native tunnel is persistent. Both controllers use the ordinary paid body.
func TestNativeConnectivityOrdinaryOverlayPersistsAndRejectsSubstitution(t *testing.T) {
	state := fixtureState()
	state.Players = []Player{{ID: "player-a", NationID: "nation-a", Lifecycle: PlayerActive, Controller: ControllerHuman}}
	state.Phase.ActivePlayerOrder = []string{"player-a"}
	state.Nations = []Nation{{ID: "nation-a", PublicWorks: 3}}
	state.Tiles = []Tile{{ID: "home", X: 0, Terrain: TerrainPlains, Open: true}, {ID: "work", X: 1, Terrain: TerrainOcean, Open: true}}
	state.Cities = []City{{ID: "city", OwnerID: "player-a", TileID: "home"}}
	rt := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "U", Domain: DomainLand, Health: 1}}, Production: []rules.RuntimeProduction{{ID: "U", Kind: "unit"}}, Movement: rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 1, Domains: []string{DomainLand}}, {ID: TerrainOcean, Cost: 1, Domains: []string{DomainSea}}}}, TerrainImprovements: []rules.RuntimeTerrainImprovementDefinition{{ID: "T", BuildTurns: 1, PublicWorksCost: 2}}, NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: TerrainPlains, Movement: rules.NativeMoveLand}, {ID: TerrainOcean, Movement: rules.NativeMoveSea}}, Improvements: []rules.NativeConnectivityImprovement{{ID: "T", AddsLand: true, CanalTunnel: true}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}
	_, _, err = buildTerrainImprovement(&state, "player-a", BuildImprovementPayload{TileID: "work", ImprovementID: "T"}, &rt)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Overlays) != 1 || state.Overlays[0].NativeConnectivity == nil || !state.Overlays[0].NativeConnectivity.CanalTunnel || state.Nations[0].PublicWorks != 1 {
		t.Fatal("ordinary paid native tunnel missing", state.Overlays)
	}
	advanceTerraform(&state)
	advanceTerraform(&state)
	if len(state.Overlays) != 1 || state.Overlays[0].Remaining != 0 {
		t.Fatal("zero-yield tunnel discarded")
	}
	rawState, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(rawState)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Overlays[0].NativeConnectivity == nil || !restored.Overlays[0].NativeConnectivity.CanalTunnel {
		t.Fatal("restart lost native tunnel")
	}
	copy := cloneStateForNormalization(restored)
	copy.Overlays[0].NativeConnectivity.CanalTunnel = false
	if !restored.Overlays[0].NativeConnectivity.CanalTunnel {
		t.Fatal("execution copy aliases native profile")
	}
	if err := validateNativeConnectivityOverlays(copy); err == nil {
		t.Fatal("substituted tunnel state admitted")
	}
}

func TestObservedNativeCellUsesCurrentCategoryNotSurvivingOverlay(t *testing.T) {
	tile := Tile{ID: "t", Terrain: "sea", NativeEnvironment: &NativeCellEnvironment{Version: NativeCellEnvironmentVersion, TileID: "t", TerrainID: "sea", Movement: rules.NativeMoveSea, CanalTunnelCleared: true, Categories: &NativeCellCategories{Version: rules.NativeCellObjectsVersion}}}
	i := Inspector{state: State{Tiles: []Tile{tile}}, runtime: &rules.RuntimeRules{NativeCellObjectsVersion: rules.NativeCellObjectsVersion, NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion}, Movement: rules.RuntimeMovement{Terrains: []rules.RuntimeTerrain{{ID: "sea"}}}}}
	c, err := i.CurrentNativeConnectivity("t")
	if err != nil || c == nil || c.CanalTunnel || c.Movement != rules.NativeMoveSea {
		t.Fatal(c, err)
	}
	i.state.Tiles[0].NativeEnvironment = nil
	if c, err = i.CurrentNativeConnectivity("t"); err != nil || c != nil {
		t.Fatalf("missing save data should withhold connectivity, not break the viewer: %v %v", c, err)
	}
}
