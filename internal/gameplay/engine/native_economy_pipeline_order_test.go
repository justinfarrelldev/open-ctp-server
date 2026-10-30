package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"testing"
)

func TestNativePipelineSourceZThenARiotRNGNotLexicographicOrder(t *testing.T) {
	for _, ai := range []bool{false, true} {
		state, runtime := nativePipelineState(t)
		if ai {
			state.Players[0].Controller = ControllerAI
		}
		state.Cities[0].ID = "Z"
		state.Cities[0].NativeEconomy.CityID = "Z"
		state.Cities[0].NativeEconomy.Ecology.CityID = "Z"
		state.Cities[0].NativeEconomy.Capital.CityID = "Z"
		for n := range state.Tiles {
			if state.Tiles[n].InfluenceCityID == "home" {
				state.Tiles[n].InfluenceCityID = "Z"
			}
		}
		state.Nations[0].NativeEconomy.CityOrder.IDs = []string{"Z"}
		state.Cities[0].Effects = []Effect{{ID: "actual-timed", Kind: EffectHappiness, Value: -10}}
		a := state.Cities[0]
		a.ID = "A"
		a.TileID = "other"
		a.NativeEconomy = nil
		state.Cities = append(state.Cities, a)
		state.Tiles = append(state.Tiles, Tile{ID: "other", X: 10, Terrain: "TERRAIN_PLAINS", OwnerID: "player-a", InfluenceCityID: "A"})
		if err := initializeNativeCityEconomy(&state, "A", runtime); err != nil {
			t.Fatal(err)
		}
		rng := ctp2rng.New(123)
		state.RetailRNG = &rng
		// Force storage into ordinary canonical ID order before actual execution.
		raw, err := CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		state, err = DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		next, err := RecalculateRound(state)
		if err != nil {
			t.Fatal(err)
		}
		z, _ := cityByID(next, "Z")
		aCity, _ := cityByID(next, "A")
		// Original seed123:543254104%100=4,552583698%100=98.
		// Both65 happiness=>8percent. Actual birthZ gets4/riot; laterA gets98.
		// A's single actual cell:production6-ceil(6*.20 crime)=4.
		if !z.Rioting || aCity.Rioting || z.NativeEconomy.NetProduction != 0 || aCity.NativeEconomy.NetProduction != 4 {
			t.Fatalf("AI=%v source order/RNG/production swapped: Z=%+v A=%+v", ai, z, aCity)
		}
	}
}

// Player's actual city array is append/stable-delete, not canonical ID sort.
func TestNativePipelineActualOwnedCityOrderSurvivesCanonicalSort(t *testing.T) {
	state, runtime := nativePipelineState(t)
	state.Cities[0].ID = "Z"
	for n := range state.Tiles {
		if state.Tiles[n].InfluenceCityID == "home" {
			state.Tiles[n].InfluenceCityID = "Z"
		}
	}
	state.Cities[0].NativeEconomy.CityID = "Z"
	state.Cities[0].NativeEconomy.Ecology.CityID = "Z"
	state.Cities[0].NativeEconomy.Capital.CityID = "Z"
	state.Nations[0].NativeEconomy.CityOrder.IDs = []string{"Z"}
	other := state.Cities[0]
	other.ID = "A"
	other.TileID = "other"
	other.NativeEconomy = nil
	state.Tiles = append(state.Tiles, Tile{ID: "other", X: 10, Terrain: "TERRAIN_PLAINS", OwnerID: "player-a", InfluenceCityID: "A"})
	state.Cities = append(state.Cities, other)
	if err := initializeNativeCityEconomy(&state, "A", runtime); err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := nativePipelineCityOrder(restored)
	if err != nil || len(ids) != 2 || ids[0] != "Z" || ids[1] != "A" {
		t.Fatalf("actual order replaced by sortedsnapshot: %v %v", ids, err)
	}
	restored.Nations[0].NativeEconomy.CityOrder = nil
	if _, err := nativePipelineCityOrder(restored); err == nil {
		t.Fatal("missing order backfilled from sorted/census snapshot")
	}
}
