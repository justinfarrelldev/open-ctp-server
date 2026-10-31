package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"testing"
)

func TestNativeWorldActualFirstFloodPhaseRetainsIdentitiesAndRiverRNG(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		state, runtime := nativeWorldHistoryState(t)
		state.Players[0].Controller = controller
		state.Cities = nil
		state.Nations[0].NativeEconomy.CityOrder.IDs = []string{}
		grid, _ := topology.New(topology.Flat, 2, 2)
		state.Topology = &grid
		state.Tiles = []Tile{{ID: "a", Terrain: "TERRAIN_SWAMP"}, {ID: "b", X: 1, Terrain: "TERRAIN_SWAMP"}, {ID: "c", Y: 1, Terrain: "TERRAIN_SWAMP"}, {ID: "d", X: 1, Y: 1, Terrain: "TERRAIN_SWAMP"}}
		runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "native-flood-literal", TriggerLevels: []int64{1, 100}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
		repinNativePipeline(t, &state, runtime)
		state.Pollution.Native.RulesHash = state.Rules.ContentHash
		for n := range state.Nations {
			if state.Nations[n].NativeEconomy != nil && state.Nations[n].NativeEconomy.Ecology != nil {
				state.Nations[n].NativeEconomy.Ecology.RulesHash = state.Rules.ContentHash
			}
		}
		state.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 2
		rng := ctp2rng.New(123)
		state.RetailRNG = &rng
		state.Overlays = []TileOverlay{{ID: "retained-farm", OwnerID: "player-a", TileID: "a", Kind: "improvement", ImprovementID: "TILEIMP_FARMS", YieldFood: 99}}
		if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err != nil {
			t.Fatal(err)
		}
		if state.Pollution.GWPhase != 1 || state.Pollution.Phase != 1 || len(state.Overlays) != 1 || state.RetailRNG.Calls != 4 {
			t.Fatalf("actualfirstGWphase/sourcewetdraws/retainedidentity %s %+v calls%d", controller, state.Pollution, state.RetailRNG.Calls)
		}
		for _, tile := range state.Tiles {
			if tile.Terrain != "TERRAIN_WATER_SHALLOW" || tile.River {
				t.Fatalf("phase0swampnotactualshallow %+v", tile)
			}
		}
		inspector, err := NewNativeEconomicInspector(state)
		if err != nil {
			t.Fatal(err)
		}
		value, err := inspector.cellYield(state.Tiles[0], false)
		if err != nil || value.Food != 10 {
			t.Fatalf("retainedfarmoldbonusafteractualflood %+v %v", value, err)
		}
		raw, err := CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		restored, err := DecodeCanonicalStateJSON(raw)
		if err != nil || restored.RetailRNG.Calls != 4 || restored.Pollution.GWPhase != 1 {
			t.Fatal("actualfloodrestartlostrawstate/RNG", err)
		}
	}
}
func TestNativeWorldActualLaterFloodPhaseAI076AndSharedRiverDrawChronology(t *testing.T) {
	state, runtime := nativeWorldHistoryState(t)
	state.Cities = nil
	state.Nations[0].NativeEconomy.CityOrder.IDs = []string{}
	grid, _ := topology.New(topology.Flat, 3, 1)
	state.Topology = &grid
	state.Tiles = []Tile{{ID: "sea", Terrain: "TERRAIN_WATER_DEEP"}, {ID: "coast", X: 1, Terrain: "TERRAIN_FOREST"}, {ID: "inland", X: 2, Terrain: "TERRAIN_FOREST"}}
	runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "native-later-flood", TriggerLevels: []int64{1, 100}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
	runtime.NativeEconomy.WorldEcology.Warming = []rules.NativeWarmingTransition{{From: "TERRAIN_FOREST", To: "TERRAIN_JUNGLE", Probability: .1}}
	runtime.NativeEconomy.WorldEcology.NextToOceanBonus = .5
	runtime.NativeEconomy.WorldEcology.FloodCoastChance = 0
	repinNativePipeline(t, &state, runtime)
	state.Pollution.Native.RulesHash = state.Rules.ContentHash
	for n := range state.Nations {
		if state.Nations[n].NativeEconomy != nil && state.Nations[n].NativeEconomy.Ecology != nil {
			state.Nations[n].NativeEconomy.Ecology.RulesHash = state.Rules.ContentHash
		}
	}
	state.Pollution.GWPhase = 1
	state.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 2
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	input, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	// TwoGWNextF, onezero-chancecoastNext100, then x-major riverseaWet1,
	// landHeight/Wet2+2. No phantomheightdrawatsea.8realsharedgeneratorcalls.
	sea, _ := tileByID(state, "sea")
	coast, _ := tileByID(state, "coast")
	inland, _ := tileByID(state, "inland")
	if state.RetailRNG.Calls != 8 || state.Pollution.GWPhase != 2 || sea.Terrain != "TERRAIN_WATER_BEACH" || coast.Terrain != "TERRAIN_JUNGLE" || inland.Terrain != "TERRAIN_FOREST" {
		t.Fatalf("actualphase1/RNG/coastalbonus: %+v calls%d", state.Tiles, state.RetailRNG.Calls)
	}
	output, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := DecodeCanonicalStateJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeEconomyWorldEcology(context.Background(), &replay, "player-a"); err != nil {
		t.Fatal(err)
	}
	replayed, _ := CanonicalStateJSON(replay)
	if string(output) != string(replayed) {
		t.Fatal("realglobalcallbackrestart/replaydiverged")
	}
}

func TestNativeWorldProfileCannotFallBackToLegacyAllPlayerYear(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	before, _ := CanonicalStateJSON(state)
	if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "native-world-legacy-year-denied", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources()); err == nil {
		t.Fatal("newworldprofile silentlyusedlegacytilepollution/allplayeryear")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejectedlegacyyearpublishednativecallbacks/cash/RNG")
	}
}

func TestNativeWorldAI076WarmingCoastalBonusNeverLeaksIntoInland(t *testing.T) {
	state, runtime := nativeWorldHistoryState(t)
	state.Cities = nil
	state.Nations[0].NativeEconomy.CityOrder.IDs = []string{}
	grid, _ := topology.New(topology.Flat, 3, 1)
	state.Topology = &grid
	state.Tiles = []Tile{{ID: "sea", Terrain: "TERRAIN_WATER_DEEP"}, {ID: "coast", X: 1, Terrain: "TERRAIN_FOREST"}, {ID: "inland", X: 2, Terrain: "TERRAIN_FOREST"}}
	runtime.NativeEconomy.WorldEcology.Warming = []rules.NativeWarmingTransition{{From: "TERRAIN_FOREST", To: "TERRAIN_JUNGLE", Probability: .1}}
	runtime.NativeEconomy.WorldEcology.NextToOceanBonus = .5
	runtime.NativeEconomy.WorldEcology.FloodCoastChance = 0
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	g, err := newNativeWorldGrid(context.Background(), &state, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.warmingPhase(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	// First coastal .543254104<.1+.5 succeeds. Next inland .552583698>.1
	// fails: no stale .5 from previous tile. Coastal wave stilldraws at0 chance.
	if state.Tiles[1].Terrain != "TERRAIN_JUNGLE" || state.Tiles[2].Terrain != "TERRAIN_FOREST" || state.RetailRNG.Calls != 3 {
		t.Fatalf("AI076 coastal state leaked inland: %+v calls%d", state.Tiles, state.RetailRNG.Calls)
	}
}
func TestNativeWorldActualFloodRegeneratesRiverFromAI080FullRegionHead(t *testing.T) {
	state, runtime := nativeWorldHistoryState(t)
	state.Cities = nil
	state.Nations[0].NativeEconomy.CityOrder.IDs = []string{}
	grid, _ := topology.New(topology.Flat, 4, 4)
	state.Topology = &grid
	state.Tiles = nil
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprintf("river%d:%d", x, y), X: x, Y: y, Terrain: "TERRAIN_PLAINS"})
		}
	}
	runtime.NativeEconomy.WorldEcology.RiverCellWidth = 1
	runtime.NativeEconomy.WorldEcology.RiverCellHeight = 1
	runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "native-river-flood", TriggerLevels: []int64{1, 100}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
	repinNativePipeline(t, &state, runtime)
	state.Pollution.Native.RulesHash = state.Rules.ContentHash
	for n := range state.Nations {
		if state.Nations[n].NativeEconomy != nil && state.Nations[n].NativeEconomy.Ecology != nil {
			state.Nations[n].NativeEconomy.Ecology.RulesHash = state.Rules.ContentHash
		}
	}
	state.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 2
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	// Sourcex-major(height40,wet10) draws:col0 heights4,16,16,-11;
	// col1 16,-15,-17,-15; col2 18,15,-9,-8; col3 9,0,0,-7.
	// Fullregion's stricthighest18 is(x2,y0), NOT firstcolumn(x0,y1)16.
	head, _ := tileByID(state, "river2:0")
	if !head.River || state.RetailRNG.Calls != 32 {
		t.Fatalf("actualAI080riverhead/regenerationdraws: %+v calls%d", head, state.RetailRNG.Calls)
	}
}

func TestNativeWorldAI081ActualSourceShallowSeaLandAirCapabilities(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		state, runtime := nativeWorldHistoryState(t)
		state.Players[0].Controller = controller
		for _, tc := range []struct {
			id       string
			survives bool
		}{{"UNIT_FIRE_TRIREME", true}, {"UNIT_DESTROYER", true}, {"UNIT_WARRIOR", false}, {"UNIT_FIGHTER", false}} {
			definition, known := runtime.Unit(tc.id)
			if !known || definition.Mobility == nil {
				t.Fatal("actualsourceunitmobilitymissing", tc.id)
			}
			if tc.id == "UNIT_FIRE_TRIREME" && (definition.Mobility.Movement&rules.NativeMoveShallowWater == 0 || definition.Mobility.Movement&rules.NativeMoveSea != 0) {
				t.Fatal("source fixture isn'tgenuine shallowONLY")
			}
			before := uint64(0)
			if state.RetailRNG != nil {
				before = state.RetailRNG.Calls
			}
			value, err := nativeFloodWaterSurvivor(runtime, Unit{ID: tc.id, TypeID: tc.id, OwnerID: "player-a"})
			if err != nil || value != tc.survives {
				t.Fatalf("sourceactualfloodcapability%s %s %v %v", controller, tc.id, value, err)
			}
			if state.RetailRNG != nil && state.RetailRNG.Calls != before {
				t.Fatal("floodcapabilityinventedRNG")
			}
		}
		definition, _ := runtime.Unit("UNIT_FIRE_TRIREME")
		for n := range runtime.Units {
			if runtime.Units[n].ID == definition.ID {
				runtime.Units[n].Mobility = nil
			}
		}
		if _, err := nativeFloodWaterSurvivor(runtime, Unit{TypeID: definition.ID}); err == nil {
			t.Fatal("missingactualmovementcapabilityguessedland/sea")
		}
	}
}

func TestNativeWorldAI080RiverHeadScansEveryColumnSourceTieAndEligibility(t *testing.T) {
	state, runtime := nativeWorldHistoryState(t)
	state.Cities = nil
	state.Nations[0].NativeEconomy.CityOrder.IDs = []string{}
	grid, _ := topology.New(topology.Flat, 2, 2)
	state.Topology = &grid
	state.Tiles = []Tile{{ID: "a", Terrain: "TERRAIN_PLAINS"}, {ID: "b", X: 1, Terrain: "TERRAIN_PLAINS"}, {ID: "c", Y: 1, Terrain: "TERRAIN_PLAINS"}, {ID: "d", X: 1, Y: 1, Terrain: "TERRAIN_PLAINS"}}
	g, err := newNativeWorldGrid(context.Background(), &state, runtime)
	if err != nil {
		t.Fatal(err)
	}
	heights := []int8{1, 20, 2, 3}
	index, known, err := g.riverHead(context.Background(), heights, 0, 0, 2, 2)
	if err != nil || !known || state.Tiles[index].ID != "b" {
		t.Fatalf("AI080 only firstcolumn searched: %d %v %v", index, known, err)
	}
	state.Tiles[1].River = true
	index, known, err = g.riverHead(context.Background(), heights, 0, 0, 2, 2)
	if err != nil || !known || state.Tiles[index].ID != "d" {
		t.Fatal("higherineligibleheadnotexcluded", index, known, err)
	}
	state.Tiles[1].River = false
	heights = []int8{5, 5, 5, 5}
	index, known, err = g.riverHead(context.Background(), heights, 0, 0, 2, 2)
	if err != nil || !known || index != 0 {
		t.Fatal("source strictgreater firsttiechanged")
	}
}
