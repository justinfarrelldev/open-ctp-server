package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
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

func TestNativeNoCheatEmpireDistanceUsesGovernmentBoundsNotControllerOffsets(t *testing.T) {
	state, runtime := nativePipelineState(t)
	capital := &state.Cities[0]
	capital.Effects = []Effect{{Kind: EffectCapitol}}
	city := *capital
	city.ID = "other"
	city.Effects = nil
	city.NativeEconomy = &NativeCityEconomyState{Capital: &NativeCapitalCostState{
		Version: NativeCapitalCostVersion, OwnerID: city.OwnerID, CityID: city.ID,
		RulesHash: state.Rules.ContentHash, Turn: state.Phase.Turn, Cost: 450,
	}}
	d := runtime.DifficultyEffects()
	d.DistanceFromCapitol = 40
	d.AIDistanceFromCapitol = -440
	g := map[string]float64{"EmpireDistanceScale": .01, "MinEmpireDistance": 50, "MaxEmpireDistance": 480}
	inspector := NativeEconomicInspector{state: state, runtime: runtime, effects: map[string]nativeEconomicEffects{}}
	for _, selected := range []bool{false, true} {
		want := -4.3
		if selected {
			runtime.NativeDifficultyPolicy = &rules.RuntimeNativeDifficultyPolicy{Version: rules.NativeNoCheatDifficultyVersion, MaxSameTiles: 4}
			want = -4
		}
		for _, controller := range []string{ControllerHuman, ControllerAI} {
			inspector.state.Players[0].Controller = controller
			got, err := inspector.nativeEmpireDistance(city, state.Nations[0], g, nativeEconomicEffects{})
			if err != nil || math.Abs(got-want) > 1e-9 {
				t.Fatalf("selected=%t %s: distance penalty %v, want %v (%v)", selected, controller, got, want, err)
			}
		}
	}
	for cost, want := range map[int]float64{20: 0, 700: -4.3} {
		city.NativeEconomy.Capital.Cost = cost
		got, err := inspector.nativeEmpireDistance(city, state.Nations[0], g, nativeEconomicEffects{})
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Fatalf("selected government floor/cap failed at cost %d: %v, want %v (%v)", cost, got, want, err)
		}
	}
	city.NativeEconomy.Capital = nil
	if _, err := inspector.nativeEmpireDistance(city, state.Nations[0], g, nativeEconomicEffects{}); err == nil {
		t.Fatal("selected policy must not synthesize missing capital path history")
	}

}
