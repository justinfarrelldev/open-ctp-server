package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func nativeEcologyState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativePipelineState(t)
	runtime.PollutionDisabled = false
	for n := range runtime.StartingAdvances.Difficulties {
		p := &runtime.StartingAdvances.Difficulties[n].Effects.Pollution
		p.PopulationStart = 1
		p.PopulationRatio = 3
		p.ProductionStart = 1
		p.ProductionRatio = 2
	}
	for n := range runtime.NativeEconomy.PipelineGovernments {
		if runtime.NativeEconomy.PipelineGovernments[n].ID == "GOV_NATIVE_TEST" {
			runtime.NativeEconomy.PipelineGovernments[n].PollutionCoefficient = 1.25
		}
	}
	runtime.NativeEconomy.Governments[len(runtime.NativeEconomy.Governments)-1].Values["PollutionUnhappyCoef"] = .01
	fields, _ := json.Marshal([]rules.RetailRawField{{Key: "PollutionAmount", Values: []string{"2.75"}}, {Key: "PopulationPollutionPercent", Values: []string{".25"}}, {Key: "ProductionPollutionPercent", Values: []string{"-.1"}}})
	runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B_ECOLOGY", Kind: ProductionBuilding, Cost: 1})
	runtime.NativeEconomy.Buildings = append(runtime.NativeEconomy.Buildings, rules.NativeEconomyAsset{ID: "B_ECOLOGY", Cost: 1, ObsoleteBy: []string{}, RawFields: fields})
	repinNativePipeline(t, &state, runtime)
	state.Cities[0].Buildings = []Building{{ID: "B_ECOLOGY"}}
	state.Cities[0].NativeEconomy.GrossProduction = 12
	return state, runtime
}

func TestNativePipelineActualCurrentGrossProductionFeedsEcologyNotPreviousYear(t *testing.T) {
	state, runtime := nativeEcologyState(t)
	first, err := RecalculateRound(state)
	if err != nil {
		t.Fatal(err)
	}
	if first.Cities[0].NativeEconomy.GrossProduction != 12 || first.Cities[0].NativeEconomy.Ecology.Total != 35 {
		t.Fatalf("firstactualsourceyear: %+v", first.Cities[0].NativeEconomy)
	}
	if err := advanceNativeTreasury(&first, runtime); err != nil {
		t.Fatal(err)
	}
	first.Phase.Turn++
	minusOne := -1
	first.Nations[0].Workday = &minusOne
	next, err := RecalculateRound(first)
	if err != nil {
		t.Fatal(err)
	}
	cache := next.Cities[0].NativeEconomy
	// Actualnext production ceil(12*(1-(-1)*.15))=14. Industrial
	// trunc((14-1)*2*1.25)=32. Total7+32+1-3+2=39, NOT prior35.
	if cache.GrossProduction != 14 || cache.Ecology.Industrial != 32 || cache.Ecology.Total != 39 {
		t.Fatalf("pollution usedstale priorproduction: %+v", cache)
	}
}

func TestNativePipelineEcologySourceRoundingCurrentHappinessAndReadonlyRNG(t *testing.T) {
	state, runtime := nativeEcologyState(t)
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	cache := state.Cities[0].NativeEconomy.Ecology
	// Source truncations: population (3-1)*3*1.25 ->7; production
	// (12-1)*2*1.25 ->27; total7+27+trunc(7*.25)+trunc(27*-.1)+trunc2.75=35.
	if cache == nil || cache.Population != 7 || cache.Industrial != 27 || cache.Total != 35 || cache.FoodVat != 0 || math.Abs(state.Cities[0].NativeEconomy.Happiness-74.65) > 1e-12 {
		t.Fatalf("literal native ecology callback: %+v city%+v", cache, state.Cities[0].NativeEconomy)
	}
	original := ctp2rng.New(123)
	state.RetailRNG = &original
	before := state.RetailRNG.Calls
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 3; n++ {
		result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
		if err != nil || !result.HappinessKnown || math.Abs(result.Happiness-74.65) > 1e-12 {
			t.Fatal("readonly candidate recalculated retained pollution", err)
		}
	}
	if state.RetailRNG.Calls != before {
		t.Fatal("readonly ecology consumed global RNG")
	}
}

func TestNativePipelineAI073ProtectedCenterAndLastPositionReachable(t *testing.T) {
	for _, seed := range []int32{3, 5} {
		state, runtime := nativeEcologyState(t)
		state.Tiles = nil
		for y := -1; y <= 1; y++ {
			for x := -1; x <= 1; x++ {
				id := fmt.Sprintf("e%d:%d", x, y)
				if x == 0 && y == 0 {
					id = "a"
				}
				state.Tiles = append(state.Tiles, Tile{ID: id, X: x, Y: y, Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"})
			}
		}
		runtime.NativeEconomy.PipelineConstants.LocalPollutionLevel = 0
		runtime.NativeEconomy.PipelineConstants.LocalPollutionChance = 1
		repinNativePipeline(t, &state, runtime)
		rng := ctp2rng.New(seed)
		state.RetailRNG = &rng
		if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
			t.Fatal(err)
		}
		dead := []string{}
		for _, tile := range state.Tiles {
			if tile.Terrain == "TERRAIN_DEAD" {
				dead = append(dead, tile.ID)
			}
		}
		// Original seeds3/5 secondraw499339898/283560628 =>9slots8/4.
		// AI073: lastnoncenter8 reachable; actualcenter4 protected, no shifted5.
		if state.RetailRNG.Calls != 2 || (seed == 3 && (len(dead) != 1 || dead[0] != "e1:1")) || (seed == 5 && len(dead) != 0) {
			t.Fatalf("AI073 seed%d shifted/skipped slot: %v calls%d", seed, dead, state.RetailRNG.Calls)
		}
	}
}

func TestNativePipelineWrappedDuplicateCenterSelectionDoesNotKillNeighbor(t *testing.T) {
	state, runtime := nativeEcologyState(t)
	grid, _ := topology.New(topology.Donut, 2, 1)
	state.Topology = &grid
	state.Tiles = []Tile{{ID: "a", Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"}, {ID: "b", X: 1, Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"}}
	runtime.NativeEconomy.PipelineConstants.LocalPollutionLevel = 0
	runtime.NativeEconomy.PipelineConstants.LocalPollutionChance = 1
	repinNativePipeline(t, &state, runtime)
	rng := ctp2rng.New(13)
	state.RetailRNG = &rng
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	// Secondraw420443548%9=7 duplicatedcenter (b,a,b,b,a,b,b,A,b).
	// Dedup2slots would erroneously selectneighbor420443548%2=0.
	for _, tile := range state.Tiles {
		if tile.Terrain != "TERRAIN_PLAINS" {
			t.Fatalf("duplicatecenter protection lost: %+v", tile)
		}
	}
	if state.RetailRNG.Calls != 2 {
		t.Fatal("duplicatecenter added RNG draw")
	}
}

func TestNativePipelineLocalPollutionExcludesCompetingActualCityInfluence(t *testing.T) {
	state, runtime := nativeEcologyState(t)
	state.Tiles = nil
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			id := fmt.Sprintf("e%d:%d", x, y)
			if x == 0 && y == 0 {
				id = "a"
			}
			influence := "home"
			if x == -1 && y == 1 {
				influence = "competing-city"
			}
			state.Tiles = append(state.Tiles, Tile{ID: id, X: x, Y: y, Terrain: "TERRAIN_PLAINS", InfluenceCityID: influence, OwnerID: "player-a"})
		}
	}
	state.Cities = append(state.Cities, City{ID: "competing-city", OwnerID: "player-a", FounderID: "player-a", TileID: "e-1:1", Population: 1})
	if err := initializeNativeCityEconomy(&state, "competing-city", runtime); err != nil {
		t.Fatal(err)
	}
	runtime.NativeEconomy.PipelineConstants.LocalPollutionLevel = 0
	runtime.NativeEconomy.PipelineConstants.LocalPollutionChance = 1
	repinNativePipeline(t, &state, runtime)
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	// 104/1000 chance gate; actual OWN influence8 slots:552583698%8=2.
	// Rectangular projection ordinal2=(+1,-1), NOT same-nation competingcenter.
	foreign, _ := tileByID(state, "e-1:1")
	target, _ := tileByID(state, "e1:-1")
	if foreign.Terrain != "TERRAIN_PLAINS" || target.Terrain != "TERRAIN_DEAD" || state.RetailRNG.Calls != 2 {
		t.Fatalf("unfiltered circle notactual cityinfluence: competitor%+v target%+v calls%d", foreign, target, state.RetailRNG.Calls)
	}
}

func TestNativePipelineWrappedInfluencePositionsRetainMultiplicity(t *testing.T) {
	state, runtime := nativeEcologyState(t)
	grid, _ := topology.New(topology.Donut, 2, 1)
	state.Topology = &grid
	state.Tiles = []Tile{{ID: "a", Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"}, {ID: "b", X: 1, Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"}}
	i, err := newNativeEconomicInspector(state, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	positions, err := i.nativeInfluencePositions(context.Background(), state.Cities[0])
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"b", "a", "b", "b", "a", "b", "b", "a", "b"}
	if len(positions) != len(want) {
		t.Fatalf("wrapped positions deduplicated: %+v", positions)
	}
	for n, id := range want {
		if positions[n].ID != id {
			t.Fatalf("position%d=%s want%s", n, positions[n].ID, id)
		}
	}
	state.Tiles[0].InfluenceCityID = ""
	i, err = newNativeEconomicInspector(state, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = i.nativeInfluencePositions(context.Background(), state.Cities[0]); err == nil {
		t.Fatal("missing actualcenter influence fabricated global membership")
	}
}

func TestNativePipelineLocalPollutionActualGlobalRNGAndTerrainTransition(t *testing.T) {
	state, runtime := nativeEcologyState(t)
	state.Tiles = nil
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			id := fmt.Sprintf("e%d:%d", x, y)
			if x == 0 && y == 0 {
				id = "a"
			}
			state.Tiles = append(state.Tiles, Tile{ID: id, X: x, Y: y, Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"})
		}
	}
	runtime.NativeEconomy.PipelineConstants.LocalPollutionLevel = 0
	runtime.NativeEconomy.PipelineConstants.LocalPollutionChance = 1
	repinNativePipeline(t, &state, runtime)
	original := ctp2rng.New(123)
	state.RetailRNG = &original
	state.Overlays = []TileOverlay{{ID: "actual-improvement", TileID: "e-1:1", Kind: "improvement", YieldFood: 1}}
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	// Original seed123:543254104%1000=104,552583698%9=6. Source
	// declared rectangular projection ordinal6=(-1,+1). ALLnine positions
	// genuinely belong tohome. Center remains in the influence-filtered list.
	// AI073 counts center positions rather than shifting post-center ordinals.
	if state.RetailRNG.Calls != 2 {
		t.Fatal("local pollution draw chronology", state.RetailRNG.Calls)
	}
	tile, _ := tileByID(state, "e-1:1")
	if tile.Terrain != "TERRAIN_DEAD" || len(state.Overlays) != 0 {
		t.Fatalf("actual Cell::Kill/improvement removal failed: %+v", tile)
	}
	center, _ := tileByID(state, "a")
	if center.Terrain != "TERRAIN_PLAINS" {
		t.Fatal("local pollution killed actual center")
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal(err)
	}
}
