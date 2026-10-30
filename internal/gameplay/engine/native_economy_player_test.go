package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This is fresh fixture assembly, not migration of the v1 game's history.
func nativeEconomyV2State(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativeEconomyState(t)
	runtime.NativeEconomy.Version = rules.NativeEconomyVersionV2
	for n := range runtime.NativeEconomy.Governments {
		for _, name := range []string{"HomeDefeatDecay", "HomeDefeatCoef", "OverseasDefeatDecay", "OverseasDefeatCoef"} {
			runtime.NativeEconomy.Governments[n].Values[name] = 0
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	cities := state.Cities
	state.Cities = nil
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

func TestNativeEconomyV2RawPlayerDefeatBeforeCityOnceAndReadonly(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, runtime := nativeEconomyV2State(t)
			state.Players[0].Controller = controller
			for n := range runtime.NativeEconomy.Governments {
				if runtime.NativeEconomy.Governments[n].ID == "GOV_NATIVE_TEST" {
					g := runtime.NativeEconomy.Governments[n].Values
					g["HomeDefeatDecay"] = .25
					g["HomeDefeatCoef"] = .125
					g["OverseasDefeatDecay"] = .5
					g["OverseasDefeatCoef"] = .5
				}
			}
			raw, hash, _ := rules.CanonicalRuntimeDefinitions(*runtime)
			state.Rules.Definitions = raw
			state.Rules.ContentHash = hash
			state.Cities[0].NativeEconomy.RulesHash = hash
			for n := range state.Nations {
				state.Nations[n].NativeEconomy.RulesHash = hash
			}
			state.Tiles = append(state.Tiles, Tile{ID: "loss-abroad", X: 10, Y: 10, Terrain: "TERRAIN_PLAINS", OwnerID: "player-b"})
			recordUnitLossForPeaceMovement(&state, Unit{OwnerID: "player-a", TileID: "a"})
			recordUnitLossForPeaceMovement(&state, Unit{OwnerID: "player-a", TileID: "loss-abroad"})
			if state.Nations[0].PeaceMovement == nil || state.Nations[0].PeaceMovement.UnitsLostHome != 1 || state.Nations[0].PeaceMovement.UnitsLostOverseas != 1 {
				t.Fatal("actual integer casualty producer fixture changed")
			}

			next, err := RecalculateRound(state)
			if err != nil {
				t.Fatal(err)
			}
			cache := next.Nations[0].NativeEconomy
			if cache.RawHomeDefeat != .125 || cache.RawOverseasDefeat != .5 || next.Cities[0].NativeEconomy.Happiness != 74.625 {
				t.Fatalf("source raw player-before-city chronology: %+v city%+v", cache, next.Cities[0].NativeEconomy)
			}
			before, _ := CanonicalStateJSON(next)
			if err := advancePeaceMovement(&next, runtime); err != nil {
				t.Fatal(err)
			}
			inspector, _ := NewNativeEconomicInspector(next)
			for n := 0; n < 3; n++ {
				result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
				if err != nil || !result.HappinessKnown || result.Happiness != 74.625 {
					t.Fatal("fresh quote decayed player history", err)
				}
			}
			after, _ := CanonicalStateJSON(next)
			if !bytes.Equal(before, after) {
				t.Fatal("same-year/readonly player decay compounded")
			}
			next.Phase.Turn++
			if err := advancePeaceMovement(&next, runtime); err != nil {
				t.Fatal(err)
			}
			if next.Nations[0].NativeEconomy.RawHomeDefeat != .09375 || next.Nations[0].NativeEconomy.RawOverseasDefeat != .25 {
				t.Fatal("literal next-year source fractional decay")
			}
			encoded, _ := CanonicalStateJSON(next)
			restored, err := DecodeCanonicalStateJSON(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if restored.Nations[0].NativeEconomy.RawHomeDefeat != .09375 {
				t.Fatal("restart rounded source player history")
			}
			owned, err := cloneOwnedState(restored)
			if err != nil {
				t.Fatal(err)
			}
			owned.Nations[0].NativeEconomy.RawHomeDefeat = 999
			if restored.Nations[0].NativeEconomy.RawHomeDefeat != .09375 {
				t.Fatal("native player execution clone aliases source")
			}
		})
	}
}

func TestNativeEconomyV2AbsentPlayerHistoryStaysUnknownAndClosed(t *testing.T) {
	state, runtime := nativeEconomyV2State(t)
	state.Nations[0].NativeEconomy = nil
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil || result == nil || result.HappinessKnown || result.GrossProduction != 12 {
		t.Fatal("missing player history became zero or hid independent metric", err)
	}
	if err := advancePeaceMovement(&state, runtime); err == nil || state.Nations[0].NativeEconomy != nil {
		t.Fatal("year callback invented absent player history")
	}
	if err := InitializeNativeEconomyPlayer(&state, "player-a"); err == nil {
		t.Fatal("fresh constructor backfilled an existing city's player")
	}
	var malformed NativeNationEconomyState
	if json.Unmarshal([]byte(`{"version":"ctp2-source-economy-v2"}`), &malformed) == nil {
		t.Fatal("incomplete player history accepted")
	}
}
