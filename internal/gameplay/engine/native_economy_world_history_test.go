package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"os"
	"path/filepath"
	"testing"
)

func nativeWorldHistoryState(t *testing.T, configure ...func(*rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativeEcologyState(t)
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("set CTP_ORIGINAL_AI_INSTALLATION for complete native world catalog")
	}
	dir := filepath.Join(root, "ctp2_data", "default", "gamedata")
	db, err := rules.LoadRetailRulesFromDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	full, err := rules.ImportNativeEconomicPipeline(dir, rules.ProjectRetailRuntime(db))
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeEconomy.WorldEcology = full.WorldEcology
	pwRaw, err := os.ReadFile(filepath.Join(dir, "tileimp.txt"))
	if err != nil {
		t.Fatal(err)
	}
	pwRecords, err := rules.ParseRetailRawRecords("tileimp.txt", pwRaw, rules.RetailCatalog{Kind: "terrain_improvement", Prefixes: []string{"TILEIMP_"}})
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativePublicWorks, err = rules.ImportNativePublicWorks(pwRecords)
	if err != nil {
		t.Fatal(err)
	}
	for _, apply := range configure {
		apply(runtime)
	}
	repinNativePipeline(t, &state, runtime)
	cities := state.Cities
	state.Cities = nil
	state.Units = nil
	state.Pollution = nil
	grid, _ := topology.New(topology.Flat, 2, 2)
	state.Topology = &grid
	state.Tiles = append(state.Tiles, Tile{ID: "unowned-fourth", X: 1, Y: 1, Terrain: "TERRAIN_PLAINS"})
	for n := range state.Nations {
		state.Nations[n].NativeEconomy = nil
	}
	if err := InitializeNativeEconomyWorld(&state); err != nil {
		t.Fatal(err)
	}
	for _, p := range state.Players {
		if err := InitializeNativeEconomyPlayer(&state, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	state.Cities = cities
	for n := range state.Cities {
		state.Cities[n].NativeEconomy = nil
		if err := initializeNativeCityEconomy(&state, state.Cities[n].ID, runtime); err != nil {
			t.Fatal(err)
		}
	}
	return state, runtime
}

func TestNativeWorldHistoryGenuineFreshShapesAndActualPlayerPollutionCallbacks(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	if state.Nations[0].MaxCityCount != 1 {
		t.Fatal("actualnativebirth didn't retain first-city history for later readiness")
	}
	p := state.Nations[0].NativeEconomy.Ecology
	if p == nil || len(p.PollutionHistory) != 1000 || len(p.EventHistory) != 5 || state.Pollution == nil || state.Pollution.Native == nil || len(state.Pollution.History) != 5 || state.Pollution.Native.NextLevel != 1 {
		t.Fatalf("source constructor shapes/defaults: %+v %+v", p, state.Pollution)
	}
	for _, v := range p.PollutionHistory {
		if v != 0 {
			t.Fatal("invented fresh pollution")
		}
	}
	p.EventHistory = []int64{10, 20, 30, 40, 50}
	if err := BeginNativeEconomyPlayerEcology(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	want := []int64{0, 10, 20, 30, 40}
	for n, v := range want {
		if p.EventHistory[n] != v {
			t.Fatalf("event begin source shift%v", p.EventHistory)
		}
	}
	state.Cities[0].NativeEconomy.Ecology.Total = 35
	if err := EndNativeEconomyPlayerEcology(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if p.PollutionHistory[0] != 35 || p.PollutionHistory[1] != 0 {
		t.Fatal("actual city pollution sum lost", p.PollutionHistory[:2])
	}
	before, _ := CanonicalStateJSON(state)
	if err := EndNativeEconomyPlayerEcology(context.Background(), &state, "player-a"); err == nil {
		t.Fatal("sameyear own pollution shifted twice")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejected duplicate history callback changed state")
	}
	state.Nations[0].NativeEconomy.Ecology = nil
	if err := BeginNativeEconomyPlayerEcology(context.Background(), &state, "player-a"); err == nil || state.Nations[0].NativeEconomy.Ecology != nil {
		t.Fatal("nil old ecology history backfilled")
	}
}
func TestNativeWorldHistoryClosedExactArraysRejectMissingAndNullEntries(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	raw, _ := json.Marshal(state.Nations[0].NativeEconomy.Ecology)
	var object map[string]json.RawMessage
	_ = json.Unmarshal(raw, &object)
	for _, bad := range []string{`[]`, `[0]`, `[null,0,0,0,0]`, `[0,0,0,0,0,0]`} {
		object["event_history"] = json.RawMessage(bad)
		body, _ := json.Marshal(object)
		var p NativePlayerEcology
		if err := json.Unmarshal(body, &p); err == nil {
			t.Fatalf("unclosed event history accepted %s", bad)
		}
	}
}

func TestNativeWorldGenuineFreshConstructorCreatesRawCellEnvironmentAtomically(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	for _, tile := range state.Tiles {
		if tile.NativeEnvironment == nil || tile.NativeEnvironment.CanalTunnelCleared || tile.NativeEnvironment.RulesHash != state.Rules.ContentHash || tile.NativeEnvironment.TerrainID != tile.Terrain {
			t.Fatal("fresh rawcellENV missing orhistoricclearinvented", tile)
		}
	}
}

func TestNativeWorldFreshEnvironmentPreflightsAllCellsAndRejectsPriorPWOrUnknownSource(t *testing.T) {
	for _, kind := range []string{"overlays", "prior-environment", "incomplete-grid", "unknown-last-terrain", "missing-source-profile"} {
		t.Run(kind, func(t *testing.T) {
			state, runtime := nativeWorldHistoryState(t)
			state.Cities = nil
			state.Units = nil
			state.Pollution = nil
			for n := range state.Nations {
				state.Nations[n].NativeEconomy = nil
			}
			prior := state.Tiles[0].NativeEnvironment
			for n := range state.Tiles {
				state.Tiles[n].NativeEnvironment = nil
			}
			switch kind {
			case "overlays":
				state.Overlays = []TileOverlay{{ID: "prior-pw", TileID: state.Tiles[0].ID, Kind: "improvement", OwnerID: "player-a", ImprovementID: "TILEIMP_ROAD"}}
			case "prior-environment":
				state.Tiles[0].NativeEnvironment = prior
			case "incomplete-grid":
				state.Tiles = state.Tiles[:len(state.Tiles)-1]
			case "unknown-last-terrain":
				state.Tiles[len(state.Tiles)-1].Terrain = "SOURCE_UNKNOWN_TERRAIN"
			case "missing-source-profile":
				runtime.NativeConnectivity = nil
				repinNativePipeline(t, &state, runtime)
			}
			before, _ := json.Marshal(state)
			if err := InitializeNativeEconomyWorld(&state); err == nil {
				t.Fatal("nongenuinefresh environment accepted", kind)
			}
			after, _ := json.Marshal(state)
			if string(before) != string(after) {
				t.Fatal("constructorpartiallypublished beforecompletepreflight", kind)
			}
		})
	}
}
