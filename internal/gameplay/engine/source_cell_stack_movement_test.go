package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strings"
	"testing"
)

func nativePhysicalWorldState(t *testing.T, configure ...func(*State, *rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativeWorldHistoryState(t)
	state.Cities = nil
	for n := range state.Tiles {
		state.Tiles[n].InfluenceCityID = ""
		state.Tiles[n].OwnerID = ""
		state.Tiles[n].NativeEnvironment = nil
	}
	state.Pollution = nil
	identity, program := nativeIdentityFixture(t)
	identityRuntime, err := runtimeRulesForState(identity)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativePersonalities = identityRuntime.NativePersonalities
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	for n := range state.Nations {
		state.Nations[n].NativeEconomy = nil
		state.Nations[n].NativeIdentity = nil
		state.Nations[n].CivilizationID = "CIV"
		state.Nations[n].MaxCityCount = 0
	}
	for n := range state.Players {
		index := n + 1
		state.Players[n].NativeIndex = &index
	}
	state.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 1, CatalogHash: program.ContentHash()}
	for _, apply := range configure {
		apply(&state, runtime)
	}
	repinNativePipeline(t, &state, runtime)
	state.AIControl.RulesHash = state.Rules.ContentHash
	for _, p := range state.Players {
		if err := InitializeNativePlayerIdentity(&state, p.ID, rules.NativeGenderMale, program); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeEconomyWorld(&state); err != nil {
		t.Fatal(err)
	}
	for _, p := range state.Players {
		if err := InitializeNativeEconomyPlayer(&state, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	return state, runtime
}

func TestSourceCellStackCanEnterRequiresRealSourceRosterAndRawTerrainNotDomains(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t)
	tile := state.Tiles[0]
	if ok, err := SourceCellStackCanEnter(state, runtime, []string{}, tile); err != nil || !ok {
		t.Fatal("actualemptycell notknowntrue", err)
	}
	appendPhysicalUnit(t, &state, "z-born-first", "player-a", tile.ID, 0)
	state.Units[len(state.Units)-1].TypeID = "UNIT_WARRIOR"
	ids, err := SourceCellUnitRoster(state, tile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, tile); err != nil || !ok {
		t.Fatal("actuallandunit onland", err)
	}
	if _, err := SourceCellStackCanEnter(state, runtime, []string{}, tile); err == nil {
		t.Fatal("caller forgedemptycell")
	}
	raw := runtime.NativeConnectivity
	runtime.NativeConnectivity = nil
	if _, err := SourceCellStackCanEnter(state, runtime, ids, tile); err == nil {
		t.Fatal("legacyDomains substitutedforrawterrain")
	}
	runtime.NativeConnectivity = raw
}

func TestSourceCellStackCanEnterLiteralIntersectionNotPerMemberAndAirSpaceBranches(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t)
	tile := state.Tiles[0]
	tile.Terrain = "TERRAIN_WATER_SHALLOW"
	tile.NativeEnvironment = nil // Raw-profile fixture, not a historical override.
	state.Tiles[0] = tile
	appendPhysicalUnit(t, &state, "z", "player-a", tile.ID, 0)
	appendPhysicalUnit(t, &state, "a", "player-a", tile.ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	state.Units[1].TypeID = "UNIT_DESTROYER"
	var first, second *rules.RuntimeUnitMobility
	for n := range runtime.Units {
		switch runtime.Units[n].ID {
		case "UNIT_WARRIOR":
			v := *runtime.Units[n].Mobility
			runtime.Units[n].Mobility = &v
			first = &v
		case "UNIT_DESTROYER":
			v := *runtime.Units[n].Mobility
			runtime.Units[n].Mobility = &v
			second = &v
		}
	}
	if first == nil || second == nil {
		t.Fatal("selected actual mobility profiles missing")
	}
	ids, _ := SourceCellUnitRoster(state, tile.ID)
	for _, test := range []struct {
		name        string
		left, right rules.NativeMovementMask
		space       bool
		want        bool
	}{
		{"nonzero-common-Land-forbids-independent-air-and-sea", rules.NativeMoveLand | rules.NativeMoveAir, rules.NativeMoveLand | rules.NativeMoveSea, false, false},
		{"zero-intersection-air-and-sea-each-enter", rules.NativeMoveAir, rules.NativeMoveSea, false, true},
		{"common-air-nonspace", rules.NativeMoveAir, rules.NativeMoveAir, false, true},
		{"common-air-forbidden-space", rules.NativeMoveAir, rules.NativeMoveAir, true, false},
		{"zero-intersection-air-source-permember-even-space", rules.NativeMoveAir, rules.NativeMoveSpace, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			first.Movement = test.left
			second.Movement = test.right
			for n := range runtime.NativeConnectivity.Terrains {
				if runtime.NativeConnectivity.Terrains[n].ID == tile.Terrain {
					if test.space {
						runtime.NativeConnectivity.Terrains[n].Movement = rules.NativeMoveSpace
					} else {
						runtime.NativeConnectivity.Terrains[n].Movement = rules.NativeMoveSea | rules.NativeMoveShallowWater
					}
				}
			}
			ok, err := SourceCellStackCanEnter(state, runtime, ids, tile)
			if err != nil || ok != test.want {
				t.Fatalf("sourceintersection want%v got%v err%v", test.want, ok, err)
			}
		})
	}
}

func TestSourceCellStackCanEnterAI082CurrentRoadEffectNotRetainedIdentityOrCapturedMovement(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t)
	tile := state.Tiles[0]
	appendPhysicalUnit(t, &state, "land", "player-a", tile.ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	ids, _ := SourceCellUnitRoster(state, tile.ID)
	state.Overlays = []TileOverlay{{ID: "actual-road", TileID: tile.ID, OwnerID: "player-a", Kind: "improvement", ImprovementID: "TILEIMP_ROAD", MovementCostDelta: -99}}
	tile.Terrain = "TERRAIN_MOUNTAIN"
	tile.NativeEnvironment = nil // Test the independently known raw BASE branch.
	state.Tiles[0] = tile
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, tile); err != nil || !ok {
		t.Fatal("legitimate CURRENT mountainroad lost", ok, err)
	}
	tile.Terrain = "TERRAIN_WATER_SHALLOW"
	state.Tiles[0] = tile
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, tile); err != nil || ok {
		t.Fatal("AI082 stale roadidentity granted land-onwater", ok, err)
	}
	state.Overlays[0].ImprovementID = "TILEIMP_UNDERSEA_TUNNEL"
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, tile); err != nil || !ok {
		t.Fatal("legitimate current OceanRoad blanket-rejected", ok, err)
	}
	runtime.NativePublicWorks = nil
	if _, err := SourceCellStackCanEnter(state, runtime, ids, tile); err == nil {
		t.Fatal("required effectpermission becameknownnone")
	}
	state.Overlays = nil
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, tile); err != nil || ok {
		t.Fatal("no-overlay branch demanded unrelatedPWmetadata", ok, err)
	}
}

func TestSourceCellStackCanEnterActualCanalClearPersistsUntilRealRecalculation(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t)
	tile := &state.Tiles[0]
	tile.Terrain = "TERRAIN_WATER_SHALLOW"
	appendPhysicalUnit(t, &state, "land", "player-a", tile.ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	state.Overlays = []TileOverlay{{ID: "actual-tunnel", TileID: tile.ID, OwnerID: "player-a", Kind: "improvement", ImprovementID: "TILEIMP_UNDERSEA_TUNNEL", NativeConnectivity: nativeImprovementConnectivity(runtime, "TILEIMP_UNDERSEA_TUNNEL")}}
	ids, _ := SourceCellUnitRoster(state, tile.ID)
	if err := RecalculateSourceCellEnvironment(&state, runtime, tile.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, *tile); err != nil || !ok {
		t.Fatal("realcompletedcanalpermission", ok, err)
	}
	grid := &nativeWorldGrid{state: &state, runtime: runtime}
	if err := grid.shallow(0); err != nil {
		t.Fatal(err)
	}
	if tile.NativeEnvironment == nil || !tile.NativeEnvironment.CanalTunnelCleared {
		t.Fatal("actualConvertToShallow didn't retain realcanalclear")
	}
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, *tile); err != nil || ok {
		t.Fatal("retainedtunnelidentity undid realcanalclear", ok, err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	ids, _ = SourceCellUnitRoster(loaded, tile.ID)
	if ok, err := SourceCellStackCanEnter(loaded, runtime, ids, *tile); err != nil || ok {
		t.Fatal("restartlost actualclear", ok, err)
	}
	if err := RecalculateSourceCellEnvironment(&loaded, runtime, tile.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := SourceCellStackCanEnter(loaded, runtime, ids, *tile); err != nil || !ok {
		t.Fatal("genuinerecalc failedtorestore currentapplicablecanal", ok, err)
	}
}

func TestNativeCellEnvironmentStrictBindingAndDeepOwnership(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t)
	if err := RecalculateSourceCellEnvironment(&state, runtime, state.Tiles[0].ID); err != nil {
		t.Fatal(err)
	}
	tile := state.Tiles[0]
	raw, err := json.Marshal(tile)
	if err != nil {
		t.Fatal(err)
	}
	envRaw, _ := json.Marshal(tile.NativeEnvironment)
	for _, bad := range []string{strings.Replace(string(envRaw), `"version":`, `"version":null,"version":`, 1), strings.Replace(string(envRaw), `"canal_tunnel_cleared":false`, `"canal_tunnel_cleared":null`, 1)} {
		var env NativeCellEnvironment
		if err := json.Unmarshal([]byte(bad), &env); err == nil {
			copy := state
			copy.Tiles = append([]Tile(nil), state.Tiles...)
			copy.Tiles[0].NativeEnvironment = &env
			if err := ValidateState(copy); err == nil {
				t.Fatal("invalidrawenvironment accepted", bad)
			}
		}
	}
	var decoded Tile
	nullMarker := strings.Replace(string(raw), `"native_environment":`+string(envRaw), `"native_environment":null`, 1)
	if err := json.Unmarshal([]byte(nullMarker), &decoded); err == nil {
		t.Fatal("null environment marker accepted")
	}
	duplicate := strings.Replace(string(raw), `"native_environment":`, `"native_environment":`+string(envRaw)+`,"native_environment":`, 1)
	if err := json.Unmarshal([]byte(duplicate), &decoded); err == nil {
		t.Fatal("duplicate environment marker accepted")
	}
	cloned := cloneStateForNormalization(state)
	cloned.Tiles[0].NativeEnvironment.CanalTunnelCleared = true
	if state.Tiles[0].NativeEnvironment.CanalTunnelCleared {
		t.Fatal("tileenvironment pointer alias")
	}
	for _, kind := range []string{"version", "rules", "tile", "terrain", "reserved"} {
		copy := cloneStateForNormalization(state)
		p := copy.Tiles[0].NativeEnvironment
		switch kind {
		case "version":
			p.Version = "bad"
		case "rules":
			p.RulesHash = "bad"
		case "tile":
			p.TileID = "foreign"
		case "terrain":
			p.TerrainID = "changed"
		case "reserved":
			p.Movement = 128
		}
		if err := ValidateState(copy); err == nil {
			t.Fatal("environment binding accepted", kind)
		}
	}
}

func TestSourceCellStackCanEnterSourceBoatWonderAndFirstPhysicalOwnerCityExemption(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t)
	tile := &state.Tiles[0]
	tile.Terrain = "TERRAIN_WATER_DEEP"
	tile.NativeEnvironment = nil // Capability fixture uses raw terrain BASE.
	appendPhysicalUnit(t, &state, "shallow-only", "player-a", tile.ID, 0)
	state.Units[0].TypeID = "UNIT_FIRE_TRIREME"
	ids, _ := SourceCellUnitRoster(state, tile.ID)
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, *tile); err != nil || ok {
		t.Fatal("shallow-only entereddeepwithoutactualwonder", ok, err)
	}
	// Source capability fixture: an existing catalog wonder carries the literal
	// AllBoatsDeepWater flag. This is NOT a claim that this selected asset has it.
	asset := &runtime.NativeEconomy.Wonders[0]
	asset.RawFields = []byte(`[{"key":"AllBoatsDeepWater"}]`)
	asset.ObsoleteBy = []string{"ADVANCE_DRAMA"}
	state.Wonders = []Wonder{{ID: asset.ID, OwnerID: "player-a"}}
	nationForID(&state, nationForPlayer(state, "player-a")).Advances = nil
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, *tile); err != nil || !ok {
		t.Fatal("sourceboatwonder flag notused", ok, err)
	}
	nation := nationForID(&state, nationForPlayer(state, "player-a"))
	nation.Advances = append(nation.Advances, "ADVANCE_DRAMA")
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, *tile); err != nil || ok {
		t.Fatal("obsoleteboatwonder retainedpermission", ok, err)
	}
	state.Cities = []City{{ID: "source-own-city", OwnerID: "player-a", TileID: tile.ID}}
	runtime.NativeConnectivity = nil
	runtime.Units = nil
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, *tile); err != nil || !ok {
		t.Fatal("sourceFIRSTphysicalowner own-cityexemption demandedirrelevantmask", ok, err)
	}
	state.Cities[0].OwnerID = "player-b"
	if _, err := SourceCellStackCanEnter(state, runtime, ids, *tile); err == nil {
		t.Fatal("foreigncity becameownexemption")
	}
}

func TestSourceCellStackCanEnterTradeOnlyNeedsActualRouteCellMembershipNotGlobalCensus(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t)
	tile := state.Tiles[0]
	appendPhysicalUnit(t, &state, "trade-only", "player-a", tile.ID, 0)
	state.Units[0].TypeID = "UNIT_CARAVAN"
	ids, _ := SourceCellUnitRoster(state, tile.ID)
	if ok, err := SourceCellStackCanEnter(state, runtime, ids, tile); err != nil || ok {
		t.Fatal("knownno-routebranch", ok, err)
	}
	state.TradeRoutes = []TradeRoute{{ID: "actual-route", SourceCityID: "source", DestinationCityID: "dest"}}
	if _, err := SourceCellStackCanEnter(state, runtime, ids, tile); err == nil {
		t.Fatal("global route census falselyproved thiscell tradepermission absent")
	}
	if err := RecalculateSourceCellEnvironment(&state, runtime, tile.ID); err == nil {
		t.Fatal("recalculation invented routecellmembership")
	}
}

func TestSourceCellStackTradeCacheDoesNotForgeCurrentPositiveOrNegativeRouteProof(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t)
	tile := state.Tiles[0]
	appendPhysicalUnit(t, &state, "trade-only", "player-a", tile.ID, 0)
	state.Units[0].TypeID = "UNIT_CARAVAN"
	ids, _ := SourceCellUnitRoster(state, tile.ID)
	state.TradeRoutes = []TradeRoute{{ID: "route-current-path-unknown", SourceCityID: "source", DestinationCityID: "dest"}}
	for _, cached := range []rules.NativeMovementMask{rules.NativeMoveLand, rules.NativeMoveLand | rules.NativeMoveTrade} {
		state.Tiles[0].NativeEnvironment.Movement = cached
		if _, err := SourceCellStackCanEnter(state, runtime, ids, tile); err == nil {
			t.Fatal("stale cachedTrade bit certified routepresence/absence", cached)
		}
	}
	g, err := newNativeWorldGrid(context.Background(), &state, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.makeBeaches(context.Background()); err != nil {
		t.Fatal(err)
	}
	prepared, err := prepareSourceCellStackMovement(state, runtime)
	if err != nil {
		t.Fatal(err)
	}
	prepared.currentMovementKnownFromActualMakeBeaches = g.currentMovementKnownFromActualMakeBeaches
	if canEnter, err := prepared.cell(state, ids, state.Tiles[0]); err != nil || canEnter {
		t.Fatal("sameactualMakeBeachessetter didn't prove its currentLand-only mask", canEnter, err)
	}
	if _, err := SourceCellStackCanEnter(state, runtime, ids, state.Tiles[0]); err == nil {
		t.Fatal("execution-only movementproof escaped into new publicquery")
	}
	clone := cloneStateForNormalization(state)
	if _, err := SourceCellStackCanEnter(clone, runtime, ids, clone.Tiles[0]); err == nil {
		t.Fatal("execution-only proof leaked through stateclone")
	}
}
