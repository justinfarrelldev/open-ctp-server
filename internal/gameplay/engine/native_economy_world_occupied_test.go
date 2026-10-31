package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"reflect"
	"testing"
)

func TestNativeWorldActualAI081FloodUsesReversePhysicalRosterAndRealCargoRemoval(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, runtime := nativePhysicalWorldState(t, func(state *State, runtime *rules.RuntimeRules) {
				grid, _ := topology.New(topology.Flat, 2, 2)
				state.Topology = &grid
				state.Tiles = []Tile{{ID: "a", X: 0, Y: 0, Terrain: "TERRAIN_FOREST"}, {ID: "b", X: 1, Y: 0, Terrain: "TERRAIN_FOREST"}, {ID: "c", X: 0, Y: 1, Terrain: "TERRAIN_FOREST"}, {ID: "d", X: 1, Y: 1, Terrain: "TERRAIN_FOREST"}}
				runtime.NativeEconomy.WorldEcology.Warming = []rules.NativeWarmingTransition{{From: "TERRAIN_FOREST", To: "TERRAIN_WATER_SHALLOW", Probability: 1}}
				runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "actual-flood", TriggerLevels: []int64{1, 100}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
			})
			state.Players[0].Controller = controller
			state.Pollution.GWPhase = 1
			state.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 2
			rng := ctp2rng.New(123)
			state.RetailRNG = &rng
			gold := state.Nations[0].Gold
			appendPhysicalUnit(t, &state, "z-air-carrier-born-first", "player-a", "a", 5)
			state.Units[len(state.Units)-1].TypeID = "UNIT_CARGO_HELICOPTER"
			appendPhysicalUnit(t, &state, "cargo", "player-a", "a", 0)
			state.Units[len(state.Units)-1].TypeID = "UNIT_WARRIOR"
			before := state.Units[len(state.Units)-1]
			state.Units[len(state.Units)-1].TransportID = "z-air-carrier-born-first"
			state.Units[len(state.Units)-1].TileID = ""
			if err := NativePhysicalUnitMutated(&state, before); err != nil {
				t.Fatal(err)
			}
			appendPhysicalUnit(t, &state, "b-shallow-only", "player-a", "a", 0)
			state.Units[len(state.Units)-1].TypeID = "UNIT_FIRE_TRIREME"
			appendPhysicalUnit(t, &state, "a-aircraft", "player-a", "a", 0)
			state.Units[len(state.Units)-1].TypeID = "UNIT_FIGHTER"
			appendPhysicalUnit(t, &state, "y-sea", "player-a", "a", 0)
			state.Units[len(state.Units)-1].TypeID = "UNIT_DESTROYER"
			if err := createArmy(&state, "player-a", armyCreatePayload{ArmyID: "flood-cohort", UnitIDs: []string{"z-air-carrier-born-first", "b-shallow-only", "a-aircraft", "y-sea"}}, runtime); err != nil {
				t.Fatal(err)
			}
			if err := InitializeNativeObserverLifecycle(&state, "player-a"); err != nil {
				t.Fatal(err)
			}
			input, _ := CanonicalStateJSON(state)
			if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err != nil {
				t.Fatal(err)
			}
			got, err := SourceCellUnitRoster(state, "a")
			if err != nil || !reflect.DeepEqual(got, []string{"b-shallow-only", "y-sea"}) {
				t.Fatal("actualAI081survivors", got, err)
			}
			actor, err := SourceActorUnitRoster(state, "player-a")
			if err != nil || !reflect.DeepEqual(actor, got) {
				t.Fatal("cargo/actorstabledeletion", actor, err)
			}
			if _, err := SourceCargoUnitRoster(state, "z-air-carrier-born-first"); err == nil {
				t.Fatal("deadcarrier retainedcargoauthority")
			}
			if state.Nations[0].Gold != gold || state.RetailRNG.Calls != 8 {
				t.Fatal("floodinventedmoney/RNG", state.Nations[0].Gold, state.RetailRNG.Calls)
			}
			army, known := armyByID(&state, "flood-cohort")
			if !known || !reflect.DeepEqual(army.UnitIDs, got) {
				t.Fatal("realarmypruning", army)
			}
			raw, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			again, err := CanonicalStateJSON(loaded)
			if err != nil || string(raw) != string(again) {
				t.Fatal("occupiedfloodrestart", err)
			}
			replay, err := DecodeCanonicalStateJSON(input)
			if err != nil {
				t.Fatal(err)
			}
			if err := BeginNativeEconomyWorldEcology(context.Background(), &replay, "player-a"); err != nil {
				t.Fatal(err)
			}
			replayed, _ := CanonicalStateJSON(replay)
			if string(raw) != string(replayed) {
				t.Fatal("actualoccupiedfloodreplaydiverged")
			}
		})
	}
}

func TestNativeWorldActualPhaseZeroKillsWholeInvalidMixedCellAfterWaterCityValidation(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, runtime := nativePhysicalWorldState(t, func(state *State, runtime *rules.RuntimeRules) {
				grid, _ := topology.New(topology.Flat, 2, 2)
				state.Topology = &grid
				state.Tiles = []Tile{{ID: "a", X: 0, Y: 0, Terrain: "TERRAIN_SWAMP"}, {ID: "b", X: 1, Y: 0, Terrain: "TERRAIN_SWAMP"}, {ID: "c", X: 0, Y: 1, Terrain: "TERRAIN_SWAMP"}, {ID: "d", X: 1, Y: 1, Terrain: "TERRAIN_SWAMP"}}
				runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "actual-phase0", TriggerLevels: []int64{1, 100}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
			})
			state.Players[0].Controller = controller
			state.Cities = []City{{ID: "real-inland-city", TypeID: "UNIT_CITY", OwnerID: "player-a", TileID: "a", Population: 1, Specialists: map[string]int{}}}
			if err := initializeNativeCityEconomy(&state, state.Cities[0].ID, runtime); err != nil {
				t.Fatal(err)
			}
			refreshCityInfluence(&state, runtime)
			appendPhysicalUnit(t, &state, "z-sea-first", "player-a", "a", 0)
			state.Units[len(state.Units)-1].TypeID = "UNIT_DESTROYER"
			appendPhysicalUnit(t, &state, "a-land-second", "player-a", "a", 0)
			state.Units[len(state.Units)-1].TypeID = "UNIT_WARRIOR"
			// Isolated AIR is allowed by final Cell.CanEnter, unlike immediate FloodArmies.
			appendPhysicalUnit(t, &state, "isolated-air", "player-a", "b", 0)
			state.Units[len(state.Units)-1].TypeID = "UNIT_FIGHTER"
			state.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 2
			rng := ctp2rng.New(123)
			state.RetailRNG = &rng
			if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err != nil {
				t.Fatal(err)
			}
			ids, err := SourceCellUnitRoster(state, "a")
			if err != nil || len(ids) != 0 || len(state.Cities) != 0 {
				t.Fatal("positive-pop landcity exemption erroneouslysaved invalid mixed stack", ids, state.Cities, err)
			}
			air, err := SourceCellUnitRoster(state, "b")
			if err != nil || !reflect.DeepEqual(air, []string{"isolated-air"}) {
				t.Fatal("phase0 incorrectlyreusedimmediateAI081airkill", air, err)
			}
			cities, err := SourceActorCityRoster(state, "player-a")
			if err != nil || len(cities) != 0 {
				t.Fatal("realcitydeath didn'tstabledelete sourcecityroster", cities, err)
			}
			if state.RetailRNG.Calls != 4 {
				t.Fatal("phase0 inventedunitlossRNG", state.RetailRNG.Calls)
			}
		})
	}
}

func TestNativeWorldActualOccupiedUnknownAndMidCallbackCancellationKeepCanonicalRNGAndHistory(t *testing.T) {
	for _, kind := range []string{"missing-physical-order", "missing-mobility", "cancel-after-flood"} {
		t.Run(kind, func(t *testing.T) {
			state, _ := nativePhysicalWorldState(t, func(state *State, runtime *rules.RuntimeRules) {
				grid, _ := topology.New(topology.Flat, 2, 2)
				state.Topology = &grid
				state.Tiles = []Tile{{ID: "a", X: 0, Y: 0, Terrain: "TERRAIN_FOREST"}, {ID: "b", X: 1, Y: 0, Terrain: "TERRAIN_FOREST"}, {ID: "c", X: 0, Y: 1, Terrain: "TERRAIN_FOREST"}, {ID: "d", X: 1, Y: 1, Terrain: "TERRAIN_FOREST"}}
				runtime.NativeEconomy.WorldEcology.Warming = []rules.NativeWarmingTransition{{From: "TERRAIN_FOREST", To: "TERRAIN_WATER_SHALLOW", Probability: 1}}
				runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "actual-rejected-flood", TriggerLevels: []int64{1, 100}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
				if kind == "missing-mobility" {
					for n := range runtime.Units {
						if runtime.Units[n].ID == "UNIT_FIGHTER" {
							runtime.Units[n].Mobility = nil
						}
					}
				}
			})
			state.Pollution.GWPhase = 1
			state.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 2
			rng := ctp2rng.New(123)
			state.RetailRNG = &rng
			appendPhysicalUnit(t, &state, "actual-air-victim", "player-a", "a", 0)
			state.Units[len(state.Units)-1].TypeID = "UNIT_FIGHTER"
			ctx := context.Context(context.Background())
			if kind == "missing-physical-order" {
				state.NativePhysicalOrder = nil
			}
			if kind == "cancel-after-flood" {
				ctx = &nativeCancelAfterChecks{Context: context.Background(), limit: 12}
			}
			before, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			if err := BeginNativeEconomyWorldEcology(ctx, &state, "player-a"); err == nil {
				t.Fatal("unavailable/cancelled actualoccupiedworldpublished", kind)
			}
			after, err := CanonicalStateJSON(state)
			if err != nil || string(before) != string(after) {
				t.Fatal("rejected/cancelled worldchangedunits/roster/RNG/history", kind, err)
			}
		})
	}
}

func TestNativeWorldActualMakeBeachesRecalculatesEveryCellMovementBeforeFinalStack(t *testing.T) {
	state, _ := nativePhysicalWorldState(t, func(state *State, runtime *rules.RuntimeRules) {
		grid, _ := topology.New(topology.Flat, 2, 2)
		state.Topology = &grid
		state.Tiles = []Tile{{ID: "a", X: 0, Y: 0, Terrain: "TERRAIN_FOREST"}, {ID: "b", X: 1, Y: 0, Terrain: "TERRAIN_FOREST"}, {ID: "c", X: 0, Y: 1, Terrain: "TERRAIN_FOREST"}, {ID: "d", X: 1, Y: 1, Terrain: "TERRAIN_FOREST"}}
		runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "actual-recalc", TriggerLevels: []int64{1, 100}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
		for n := range runtime.NativeConnectivity.Terrains {
			if runtime.NativeConnectivity.Terrains[n].ID == "TERRAIN_FOREST" {
				runtime.NativeConnectivity.Terrains[n].Movement |= rules.NativeMoveTrade
			}
		}
	})
	// Source raw-bit fixture adds Trade to a land record; this is not a claim
	// that selected retail FOREST actually carries that additional flag.
	appendPhysicalUnit(t, &state, "trade-victim", "player-a", "a", 0)
	state.Units[len(state.Units)-1].TypeID = "UNIT_CARAVAN"
	state.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 2
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if len(state.Units) != 0 {
		t.Fatal("finalstack used rawterrainunion instead of actualMakeBeachesLandprecedence")
	}
	for _, tile := range state.Tiles {
		if tile.NativeEnvironment == nil || tile.NativeEnvironment.Movement != rules.NativeMoveLand {
			t.Fatal("actualall-cellmovementreset missing", tile)
		}
	}
	if state.RetailRNG.Calls != 8 {
		t.Fatal("movementreset inventedRNG", state.RetailRNG.Calls)
	}
}
