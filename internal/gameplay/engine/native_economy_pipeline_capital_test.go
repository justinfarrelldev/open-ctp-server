package engine

import (
	"context"
	"testing"
)

func TestNativePipelineCapitalNilCanonicalHistoryFailsClosedWithoutPanic(t *testing.T) {
	state, runtime := nativePipelineState(t)
	state.Cities[0].Effects = []Effect{{Kind: EffectCapitol}}
	state.Cities[0].NativeEconomy = nil
	before, _ := CanonicalStateJSON(state)
	if _, err := newNativeAnnualContext(context.Background(), &state, runtime); err == nil {
		t.Fatal("actualcapital path backfilled missingcityhistory")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("failedcapitalpreparation published inventedhistory")
	}
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := inspector.City(context.Background(), "home", "player-a", nil, nil); err == nil && result != nil {
		t.Fatal("quote inventedmissingcapitalcityhistory")
	}
}

// WorldDistance.cpp CDMove stores the source tile cost too. All eight public
// rectangular neighbors are admitted; no terrain-domain/foreign ownership gate.
func TestNativePipelineCapitalActualWeightedCostAndRetainedReadonly(t *testing.T) {
	state, runtime := nativePipelineState(t)
	g := runtime.NativeEconomy.Governments[len(runtime.NativeEconomy.Governments)-1].Values
	g["EmpireDistanceScale"] = .001
	g["MaxEmpireDistance"] = 1000
	for n := range runtime.StartingAdvances.Difficulties {
		runtime.StartingAdvances.Difficulties[n].Effects.DistanceFromCapitol = 0
	}
	for n := range runtime.Movement.Terrains {
		if runtime.Movement.Terrains[n].ID == "TERRAIN_PLAINS" {
			runtime.Movement.Terrains[n].Cost = 100
			runtime.Movement.Terrains[n].CityCost = 100
		}
	}
	repinNativePipeline(t, &state, runtime)
	state.Cities[0].Effects = []Effect{{Kind: EffectCapitol}}
	state.Tiles = []Tile{{ID: "a", Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"}, {ID: "middle", X: 1, Terrain: "TERRAIN_PLAINS"}, {ID: "dest", X: 2, Terrain: "TERRAIN_PLAINS", InfluenceCityID: "other", OwnerID: "player-a"}}
	other := state.Cities[0]
	other.ID = "other"
	other.TileID = "dest"
	other.Effects = nil
	other.NativeEconomy = nil
	state.Cities = append(state.Cities, other)
	if err := initializeNativeCityEconomy(&state, "other", runtime); err != nil {
		t.Fatal(err)
	}
	if err := advancePeaceMovement(&state, runtime); err != nil {
		t.Fatal(err)
	}
	live, err := newNativeAnnualContext(context.Background(), &state, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if state.Cities[1].NativeEconomy.Capital == nil || state.Cities[1].NativeEconomy.Capital.Cost != 300 {
		t.Fatalf("source start+middle+destination=300: %+v", state.Cities[1].NativeEconomy)
	}
	if err := advanceNativeCityEconomy(&state, &state.Cities[1], runtime, live); err != nil {
		t.Fatal(err)
	}
	if state.Cities[1].NativeEconomy.Happiness != 74.7 {
		t.Fatalf("native retained path penalty .3: %+v", state.Cities[1].NativeEconomy)
	}
	// A later topology/cost change is not permission for a candidate probe to
	// overwrite source-maintained path history before its real callback.
	state.Tiles[1].Terrain = "TERRAIN_DEAD"
	inspector, _ := NewNativeEconomicInspector(state)
	result, err := inspector.City(context.Background(), "other", "player-a", nil, nil)
	if err != nil || result.Happiness != 74.7 {
		t.Fatalf("readonly probe replaced capital path cache: %+v %v", result, err)
	}
}
