package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

func TestNativeCityGoodDistancesGenuineConstructorRetainsHistoryAndValue(t *testing.T) {
	state, rt := nativeGoodDistanceState(t)
	state.Cities = []City{{ID: "home", Name: "Home", OwnerID: "player-a", FounderID: "player-a", TileID: "distance-0", Population: 1}}
	if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err != nil {
		t.Fatal(err)
	}
	if state.Cities[0].NativeEconomy.GoodDistances == nil {
		t.Fatal("actual city constructor omitted distance array")
	}
	if got, err := SourceResourceTradeValue(state, "home", "TERRAIN_B"); err != nil || got != 3 {
		t.Fatal("source truncation/value not destination retained distance", got, err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	restored.Tiles[3].GoodID = "" // A query MUST NOT search today's map to repair the city array.
	if got, err := SourceResourceTradeValue(restored, "home", "TERRAIN_B"); err != nil || got != 3 {
		t.Fatal("distance cache was recomputed on load/read", got, err)
	}
	clone := cloneStateForNormalization(restored)
	clone.Cities[0].NativeEconomy.GoodDistances.Distances[1].Cost = 999
	if restored.Cities[0].NativeEconomy.GoodDistances.Distances[1].Cost != 325 {
		t.Fatal("city distance child aliases trial")
	}
	before, _ := CanonicalStateJSON(restored)
	if err := initializeNativeCityEconomyContext(context.Background(), &restored, "home", rt); err == nil {
		t.Fatal("existing city history reconstructed")
	}
	after, _ := CanonicalStateJSON(restored)
	if !bytes.Equal(before, after) {
		t.Fatal("repeat constructor mutated")
	}
	restored.Cities[0].NativeEconomy.GoodDistances = nil
	if _, err := SourceResourceTradeValue(restored, "home", "TERRAIN_B"); err == nil {
		t.Fatal("old missing city array became current map proof")
	}
}

func TestNativeCityGoodDistancesSharedFoundingAndDeferredAcceptanceBothControllers(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
			state, _ := nativeGoodDistanceState(t)
			state.Phase.Mode = mode
			state.Players[0].Controller = controller
			appendPhysicalUnit(t, &state, "founder", "player-a", "distance-0", 0)
			state.Units[0].Effects = []Effect{{Kind: EffectSettler}}
			command := fixtureCommand()
			command.Type = CommandFoundCity
			command.Payload = []byte(`{"unit_id":"founder","city_id":"home","name":"Home"}`)
			next, _, _, err := ApplyContext(context.Background(), state, command, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(controller, err)
			}
			if mode == "simultaneous" || mode == "hybrid" {
				if len(next.Cities) != 0 {
					t.Fatal("queued acceptance captured city distances early", mode)
				}
				// Full source-phased queue resolution is a separate required
				// dispatcher dependency; admission is not city construction.
				continue
			}
			if len(next.Cities) != 1 || next.Cities[0].NativeEconomy == nil || next.Cities[0].NativeEconomy.GoodDistances == nil {
				t.Fatal("ordinary founding omitted retained array", controller)
			}
			if value, err := SourceResourceTradeValue(next, "home", "TERRAIN_B"); err != nil || value != 3 {
				t.Fatal(controller, value, err)
			}
			if len(state.Cities) != 0 || len(state.Units) != 1 {
				t.Fatal("ordinary city callback mutated caller", controller)
			}
		}
	}
}

type cancelWhenCityAppended struct {
	context.Context
	state *State
}

func (c cancelWhenCityAppended) Err() error {
	if len(c.state.Cities) > 0 {
		return context.Canceled
	}
	return nil
}

func TestNativeCityGoodDistancesOrdinaryContextReachesConstructor(t *testing.T) {
	state, rt := nativeGoodDistanceState(t)
	appendPhysicalUnit(t, &state, "founder", "player-a", "distance-0", 0)
	state.Units[0].Effects = []Effect{{Kind: EffectSettler}}
	command := fixtureCommand()
	command.Type = CommandFoundCity
	command.Payload = []byte(`{"unit_id":"founder","city_id":"home","name":"Home"}`)
	// This is an already-owned mutation trial. The private dispatcher must pass
	// its real context through city insertion into the potentially huge search.
	ctx := cancelWhenCityAppended{Context: context.Background(), state: &state}
	if _, err := applyCityCommandContext(ctx, &state, command, rt); err == nil {
		t.Fatal("city constructor lost actual ordinary context")
	}
	if len(state.Cities) > 0 && state.Cities[0].NativeEconomy != nil {
		t.Fatal("canceled constructor published retained child")
	}
}

func TestNativeCityGoodDistancesCapturesAfterActualCitySetRoad(t *testing.T) {
	state, rt := nativeGoodDistanceState(t)
	state.Cities = []City{{ID: "home", Name: "Home", OwnerID: "player-a", TileID: "distance-0", Population: 1}}
	if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err != nil {
		t.Fatal(err)
	}
	// CityData Initialize498–506 clears categories and executes SetRoad BEFORE
	// FindGoodDistances581. All equal enabled raw road rows here cost25;
	// terrainutil's last-row tie is TUNNEL. This must not cache old cost100.
	if got := state.Cities[0].NativeEconomy.GoodDistances.Distances[1].Cost; got != 325 {
		t.Fatal("city distances captured before actual source SetRoad", got)
	}
}

func TestNativeCityGoodDistancesFailedCellPrefixPublishesNothing(t *testing.T) {
	for _, installation := range []bool{false, true} {
		state, rt := nativeGoodDistanceState(t)
		state.Cities = []City{{ID: "home", Name: "Home", OwnerID: "player-a", TileID: "distance-0", Population: 1}}
		if installation {
			state.Tiles[0].NativeEnvironment.Categories.Installation = true
		} else {
			state.Tiles[4].NativeEnvironment.TerrainMoveCost = nil
		}
		// The unavailable installation branch must not delete an unknown pool;
		// a later bad cell must not publish an earlier valid road/cost prefix.
		before, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err == nil {
			t.Fatal("unavailable city source prefix accepted", installation)
		}
		after, err := json.Marshal(state)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("failed prefix published partial road/city history", installation, err)
		}
	}
}

func TestNativeCityGoodDistancesClosedCodecAndAtomicConstructor(t *testing.T) {
	state, rt := nativeGoodDistanceState(t)
	state.Cities = []City{{ID: "home", Name: "Home", OwnerID: "player-a", TileID: "distance-0", Population: 1}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := initializeNativeCityEconomyContext(ctx, &state, "home", rt); err == nil || state.Cities[0].NativeEconomy != nil {
		t.Fatal("canceled city constructor published", err)
	}
	state.NativeSourcePreflight = true
	if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err == nil || state.Cities[0].NativeEconomy != nil {
		t.Fatal("probe created actual distances", err)
	}
	state.NativeSourcePreflight = false
	if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"version":"ctp2-source-city-good-distances-v1","distances":null}`, `{"version":"ctp2-source-city-good-distances-v1","distances":[],"distances":[]}`, `{"version":"ctp2-source-city-good-distances-v1","distances":[{"id":"TERRAIN_A","cost":1,"private":true}]}`} {
		var distances NativeCityGoodDistances
		if err := json.Unmarshal([]byte(raw), &distances); err == nil {
			t.Fatal("malformed distance child admitted", raw)
		}
	}
	state.Cities[0].NativeEconomy.GoodDistances.Distances[1].ID = "TERRAIN_A"
	if err := ValidateState(state); err == nil {
		t.Fatal("duplicate/cross-record distances accepted")
	}
}
