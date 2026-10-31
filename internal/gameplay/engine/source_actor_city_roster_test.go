package engine

import (
	"reflect"
	"testing"
)

func TestSourceActorCityRosterReusesGenuinePhysicalOrderAndOwnsResult(t *testing.T) {
	state, _ := nativePipelineState(t)
	ids, err := SourceActorCityRoster(state, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{state.Cities[0].ID}) {
		t.Fatal("actualbirthroster", ids, err)
	}
	ids[0] = "mutated-private-copy"
	again, err := SourceActorCityRoster(state, "player-a")
	if err != nil || again[0] != state.Cities[0].ID {
		t.Fatal("caller mutatedcanonicalorder", again, err)
	}
	ids, err = SourceActorCityRoster(state, "player-b")
	if err != nil || ids == nil || len(ids) != 0 {
		t.Fatal("initializedempty mustbeknownempty", ids, err)
	}
	if _, err := SourceActorCityRoster(state, "foreign-absent"); err == nil {
		t.Fatal("unknownactor becameempty")
	}
	nation := nationForID(&state, nationForPlayer(state, "player-a"))
	nation.NativeEconomy.CityOrder = nil
	if _, err := SourceActorCityRoster(state, "player-a"); err == nil {
		t.Fatal("oldnilorder sortedcensusbootstrap")
	}
}

func TestSourceActorCityRosterRejectsWrongMarkerPinOwnerAndIncompleteCohort(t *testing.T) {
	for _, kind := range []string{"order-version", "pin", "owner", "nation-version", "nation-owner", "nation-pin", "missing-member", "foreign-member", "duplicate-member"} {
		t.Run(kind, func(t *testing.T) {
			state, _ := nativePipelineState(t)
			nation := nationForID(&state, nationForPlayer(state, "player-a"))
			order := nation.NativeEconomy.CityOrder
			switch kind {
			case "order-version":
				order.Version = "bad"
			case "pin":
				order.RulesHash = "bad"
			case "owner":
				order.OwnerID = "player-b"
			case "nation-version":
				nation.NativeEconomy.Version = "bad"
			case "nation-owner":
				nation.NativeEconomy.OwnerID = "player-b"
			case "nation-pin":
				nation.NativeEconomy.RulesHash = "bad"
			case "missing-member":
				order.IDs = []string{}
			case "foreign-member":
				state.Cities[0].OwnerID = "player-b"
			case "duplicate-member":
				order.IDs = append(order.IDs, order.IDs[0])
			}
			if _, err := SourceActorCityRoster(state, "player-a"); err == nil {
				t.Fatal("invalidphysicalcohort admitted", kind)
			}
		})
	}
}

func TestSourceActorCityRosterPhysicalAppendSurvivesCanonicalCitySorting(t *testing.T) {
	state, runtime := nativePipelineState(t)
	other := state.Cities[0]
	other.ID = "A-new-born-later"
	other.NativeEconomy = nil
	other.TileID = "later-city"
	state.Tiles = append(state.Tiles, Tile{ID: other.TileID, X: 20, Terrain: "TERRAIN_PLAINS", OwnerID: other.OwnerID, InfluenceCityID: other.ID})
	state.Cities = append(state.Cities, other)
	if err := initializeNativeCityEconomy(&state, other.ID, runtime); err != nil {
		t.Fatal(err)
	}
	first := state.Cities[0].ID
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Cities[0].ID != other.ID {
		t.Fatal("fixture didn't force canonical city sorting")
	}
	ids, err := SourceActorCityRoster(loaded, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{first, other.ID}) {
		t.Fatal("sourcebirthorder replaced by canonicalIDs", ids, err)
	}
}
