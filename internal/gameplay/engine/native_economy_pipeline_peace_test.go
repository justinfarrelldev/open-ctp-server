package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativePipelineState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativeEconomyV2State(t)
	runtime.NativeEconomy.PipelineVersion = rules.NativeEconomicPipelineV1
	for _, g := range runtime.NativeEconomy.Governments {
		runtime.NativeEconomy.PipelineGovernments = append(runtime.NativeEconomy.PipelineGovernments, rules.NativeEconomicPipelineGovernment{ID: g.ID, PollutionCoefficient: 1})
	}
	runtime.NativeEconomy.PipelineConstants = &rules.NativeEconomicPipelineConstants{BuildingProductionToValueModifier: .5, BaseStarvationProtection: 3, FoodToPollutionCoefficient: 1, DiscoveriesPollutionSizeModifier: .5, DiscoveriesPollutionProductionModifier: .01, PopulationPollutionThreshold: 16, ProductionPollutionThreshold: 200, LocalPollutionLevel: 400, LocalPollutionChance: .0005, AveragePollutionTurns: 5, PollutionForcesAnarchy: 1500}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	cities := state.Cities
	state.Cities = nil
	for n := range state.Nations {
		state.Nations[n].NativeEconomy = nil
	}
	for _, player := range state.Players {
		if err := InitializeNativeEconomyPlayer(&state, player.ID); err != nil {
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
func repinNativePipeline(t *testing.T, state *State, runtime *rules.RuntimeRules) {
	t.Helper()
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	for n := range state.Cities {
		if state.Cities[n].NativeEconomy != nil {
			state.Cities[n].NativeEconomy.RulesHash = hash
			if state.Cities[n].NativeEconomy.Capital != nil {
				state.Cities[n].NativeEconomy.Capital.RulesHash = hash
			}
			if state.Cities[n].NativeEconomy.Ecology != nil {
				state.Cities[n].NativeEconomy.Ecology.RulesHash = hash
			}
		}
	}
	for n := range state.Nations {
		if p := state.Nations[n].NativeEconomy; p != nil {
			p.RulesHash = hash
			if p.CityOrder != nil {
				p.CityOrder.RulesHash = hash
			}
			if p.Peace != nil {
				p.Peace.RulesHash = hash
			}
		}
	}
}

// PlayHap61/103–143 captures global overseas and ALREADY-per-city war before
// BeginTurnAllCities; Happy322 divides overseas only. Ordinary unit changes
// after that callback affect martial law but not same-year player peace.
func TestNativePipelinePeaceCaptureAndCurrentUnitChronology(t *testing.T) {
	state, runtime := nativePipelineState(t)
	g := runtime.NativeEconomy.Governments[len(runtime.NativeEconomy.Governments)-1].Values
	g["OverseasCoef"] = .5
	g["AtHomeRadius"] = 2
	g["WarDiscontentPerUnit"] = .5
	g["MartialLawThreshold"] = 80
	g["MartialLawEffect"] = 1
	g["MaxMartialLawUnits"] = 10
	repinNativePipeline(t, &state, runtime)
	other := state.Cities[0]
	other.ID = "other"
	other.TileID = "other-center"
	other.NativeEconomy = nil
	state.Tiles = append(state.Tiles, Tile{ID: "other-center", X: 10, Terrain: "TERRAIN_PLAINS", OwnerID: "player-a", InfluenceCityID: "other"}, Tile{ID: "army", X: 5, Terrain: "TERRAIN_PLAINS"})
	state.Cities = append(state.Cities, other)
	if err := initializeNativeCityEconomy(&state, "other", runtime); err != nil {
		t.Fatal(err)
	}
	state.Units = []Unit{{ID: "soldier", OwnerID: "player-a", TileID: "army", Attack: 1}}
	if err := advancePeaceMovement(&state, runtime); err != nil {
		t.Fatal(err)
	}
	peace := state.Nations[0].NativeEconomy.Peace
	if peace == nil || peace.Overseas != 1.5 || peace.WarDiscontent != .25 {
		t.Fatalf("global1.5, per-city war.25: %+v", peace)
	}
	state.Units[0].TileID = "other-center"
	state.Units = append(state.Units, Unit{ID: "born", OwnerID: "player-a", TileID: "a", Attack: 1, Effects: []Effect{{Kind: EffectExertsMartialLaw}}})
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil || !result.HappinessKnown || result.Happiness != 75 {
		t.Fatalf("75 -1 retained peace +1 actual martial law: %+v %v", result, err)
	}
	raw, _ := CanonicalStateJSON(state)
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Nations[0].NativeEconomy.Peace.Overseas != 1.5 {
		t.Fatal("restart replaced retained peace with current army")
	}
}

func TestNativePipelineMissingPeaceIsUnknownUntilActualCallback(t *testing.T) {
	state, runtime := nativePipelineState(t)
	state.Nations[0].NativeEconomy.Peace = nil
	raw, err := json.Marshal(state.Nations[0].NativeEconomy)
	if err != nil {
		t.Fatal(err)
	}
	var old NativeNationEconomyState
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal("old v2 cache decoder changed", err)
	}
	inspector, _ := NewNativeEconomicInspector(state)
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil || result.HappinessKnown || result.GrossProduction != 12 {
		t.Fatal("absent retained peace reconstructed as0", err)
	}
	if err := advancePeaceMovement(&state, runtime); err != nil {
		t.Fatal(err)
	}
	if state.Nations[0].NativeEconomy.Peace == nil {
		t.Fatal("real pre-city callback failed to capture current terms")
	}
}
