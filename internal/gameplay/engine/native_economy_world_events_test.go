package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"testing"
)

func TestNativeWorldCallbacksCancellationAndOwnedHistoryPublishAtomically(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	before, _ := CanonicalStateJSON(state)
	ctx := &nativeCancelAfterChecks{Context: context.Background(), limit: 5}
	if err := BeginNativeEconomyWorldEcology(ctx, &state, "player-a"); err == nil {
		t.Fatal("cancelledworldcallbackpublished")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("cancelledworldcallbackchangedhistory/physics/RNG")
	}
	cloned := cloneStateForNormalization(state)
	cloned.Pollution.Native.BeginActors = append(cloned.Pollution.Native.BeginActors, "player-a")
	cloned.Pollution.History[0] = 99
	cloned.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] = 88
	if len(state.Pollution.Native.BeginActors) != 0 || state.Pollution.History[0] != 0 || state.Nations[0].NativeEconomy.Ecology.PollutionHistory[0] != 0 {
		t.Fatal("world/playerhistoryclonealiasedcanonical")
	}
	state.Pollution = nil
	if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err == nil || state.Pollution != nil {
		t.Fatal("niloldworldcachebackfilled")
	}
}

func TestNativeWorldActualOzoneCallbackUsesSharedSourceRNGNotHighestTile(t *testing.T) {
	state, runtime := nativeWorldHistoryState(t)
	state.Cities = nil
	state.Nations[0].NativeEconomy.CityOrder.IDs = []string{}
	grid, _ := topology.New(topology.Flat, 2, 1)
	state.Topology = &grid
	state.Tiles = []Tile{{ID: "left", Terrain: "TERRAIN_PLAINS", GoodID: "actual-good"}, {ID: "right", X: 1, Terrain: "TERRAIN_PLAINS"}}
	runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "native-literal", TriggerLevels: []int64{1, 100}, DisasterTypes: []string{"POLLUTION_OZONE_DISASTER", "POLLUTION_WARNING_DISASTER"}}}
	// ExactsourceNextF .543254104/.552583698; sameeligibleband threshold .55.
	for n := range runtime.NativeEconomy.WorldEcology.Ozone {
		runtime.NativeEconomy.WorldEcology.Ozone[n].Probability = .55
	}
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
	state.Overlays = []TileOverlay{{ID: "real-overlay", TileID: "left", Kind: "improvement", OwnerID: "player-a", ImprovementID: "TILEIMP_FARM", YieldFood: 1}}
	if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if state.Pollution.Phase != 1 || !state.Pollution.Native.EventTriggered || state.RetailRNG.Calls != 2 || state.Tiles[0].Terrain != "TERRAIN_DEAD" || state.Tiles[0].GoodID != "" || state.Tiles[1].Terrain != "TERRAIN_PLAINS" || len(state.Overlays) != 0 {
		t.Fatalf("actualozoneallcells/sourceRNG/physicalaftermath: %+v %+v calls%d", state.Pollution, state.Tiles, state.RetailRNG.Calls)
	}
	before, _ := CanonicalStateJSON(state)
	if err := BeginNativeEconomyWorldEcology(context.Background(), &state, "player-a"); err == nil {
		t.Fatal("sameactualplayerworldbegin repeated")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejectedworldcallbackchangedstate/RNG")
	}
	// EndRoundaddsretainedplayerlevel2tooldglobal0, neverTile.Pollution.
	state.Tiles[1].Pollution = 999
	if err := EndNativeEconomyWorldEcology(context.Background(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Pollution.History[0] != 2 || state.Pollution.History[1] != 0 {
		t.Fatalf("globalraw history fromtileproxy: %+v", state.Pollution)
	}
}
