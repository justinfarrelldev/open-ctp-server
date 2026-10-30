package engine

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func TestNativeHappinessTimerActualFirstPassSignedExpiryAndCachedSecondPass(t *testing.T) {
	for _, remaining := range []int32{math.MinInt32, -1, 0, 1, 2, math.MaxInt32} {
		state, _ := nativePipelineState(t)
		original := &NativeHappinessTimer{Version: NativeHappinessTimerVersion, Remaining: remaining}
		state.Cities[0].Effects = []Effect{{ID: "native-source-timed", Kind: EffectHappiness, Value: 3, NativeTimer: original}}
		inspector, err := NewNativeEconomicInspector(state)
		if err != nil {
			t.Fatal(err)
		}
		quote, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
		if err != nil || quote.Happiness != 75 || original.Remaining != remaining {
			t.Fatalf("incomingbetweenpasses recomputed/decrementedretainedtimed: %+v %v", quote, err)
		}
		if err := refreshNativePipelineHappiness(&state, inspector, &state.Cities[0], true); err != nil {
			t.Fatal(err)
		}
		if state.Cities[0].NativeEconomy.Timed != 3 || state.Cities[0].NativeEconomy.Happiness != 78 {
			t.Fatal("actual source sum-before-expiry failed")
		}
		if remaining <= 1 {
			if len(state.Cities[0].Effects) != 0 {
				t.Fatalf("source timer%d didn't contributeonceandexpire", remaining)
			}
		} else {
			if len(state.Cities[0].Effects) != 1 || state.Cities[0].Effects[0].NativeTimer.Remaining != remaining-1 {
				t.Fatal("source remaining didn'tdecrementonce")
			}
		}
		if original.Remaining != remaining {
			t.Fatal("native timer mutator aliased old pointer")
		}
		raw, err := CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		state, err = DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		inspector, err = NewNativeEconomicInspector(state)
		if err != nil {
			t.Fatal(err)
		}
		if err := refreshNativePipelineHappiness(&state, inspector, &state.Cities[0], false); err != nil {
			t.Fatal(err)
		}
		quote, err = inspector.City(context.Background(), "home", "player-a", nil, nil)
		if err != nil || quote.Happiness != 78 || state.Cities[0].NativeEconomy.Timed != 3 {
			t.Fatalf("secondpass/restart lostexpiredcurrent subtotal: %+v %v", quote, err)
		}
	}
}
func TestNativeHappinessTimerOrdinaryBothControllersExpiresButLegacyZeroPermanent(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		state, _ := nativePipelineState(t)
		state.Players[0].Controller = controller
		opponent := task10State().Units[0]
		opponent.ID = "other-side"
		opponent.OwnerID = "player-b"
		opponent.TileID = "other-side-tile"
		opponent.Effects = nil
		state.Units = []Unit{opponent}
		state.Tiles = append(state.Tiles, Tile{ID: "other-side-tile", X: 20, Y: 20, Terrain: "TERRAIN_PLAINS", OwnerID: "player-b"})
		state.Cities[0].Effects = []Effect{{ID: "source-durationzero", Kind: EffectHappiness, Value: 3, NativeTimer: &NativeHappinessTimer{Version: NativeHappinessTimerVersion, Remaining: 0}}, {ID: "legacy-permanent", Kind: EffectHappiness, Value: 2}}
		command := Command{SchemaVersion: CommandSchemaV1, ID: "timer-year1", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}
		next, _, _, err := Apply(state, command, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if next.Cities[0].NativeEconomy.Happiness != 80 || len(next.Cities[0].Effects) != 1 || next.Cities[0].Effects[0].ID != "legacy-permanent" {
			t.Fatalf("%s native0/legacy0 conflated %+v", controller, next.Cities[0])
		}
		command.ID = "timer-year2"
		next, _, _, err = Apply(next, command, next.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if next.Cities[0].NativeEconomy.Happiness != 77 {
			t.Fatal("expiredtimerpersisted/legacyzeroexpired")
		}
	}
}
func TestNativeHappinessTimerOwnedCopiesAndRejectedCancelledReads(t *testing.T) {
	state, _ := nativePipelineState(t)
	effect := Effect{ID: "owned-timer", Kind: EffectHappiness, Value: -2, NativeTimer: &NativeHappinessTimer{Version: NativeHappinessTimerVersion, Remaining: 2}}
	state.Cities[0].Effects = []Effect{effect}
	cloned := cloneStateForNormalization(state)
	cloned.Cities[0].Effects[0].NativeTimer.Remaining = 10
	if state.Cities[0].Effects[0].NativeTimer.Remaining != 2 {
		t.Fatal("normalizationaliasedcanonicaltimer")
	}
	// Generic ownership covers even semantically inadmissible effect containers.
	state.Units = []Unit{{Effects: []Effect{effect}}}
	state.Cities[0].Queue = []ProductionItem{{Effects: []Effect{effect}}}
	state.Cities[0].Buildings = []Building{{Effects: []Effect{effect}}}
	state.Nations[0].Effects = []Effect{effect}
	state.Nations[0].CityReports = []CityReport{{Effects: []Effect{effect}}}
	state.Wonders = []Wonder{{Effects: []Effect{effect}}}
	state.Fog = []FogObservation{{CityEffects: []Effect{effect}}}
	cloned = cloneStateForNormalization(state)
	pointers := []*NativeHappinessTimer{cloned.Units[0].Effects[0].NativeTimer, cloned.Cities[0].Queue[0].Effects[0].NativeTimer, cloned.Cities[0].Buildings[0].Effects[0].NativeTimer, cloned.Nations[0].Effects[0].NativeTimer, cloned.Nations[0].CityReports[0].Effects[0].NativeTimer, cloned.Wonders[0].Effects[0].NativeTimer, cloned.Fog[0].CityEffects[0].NativeTimer}
	for _, p := range pointers {
		p.Remaining = 99
	}
	if effect.NativeTimer.Remaining != 2 {
		t.Fatal("referencebearingEffectclonealiasedtimer")
	}
	state, _ = nativePipelineState(t)
	state.Cities[0].Effects = []Effect{effect}
	before, _ := CanonicalStateJSON(state)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewNativeEconomicInspectorContext(ctx, state); err == nil {
		t.Fatal("cancellednativepreparationaccepted")
	}
	if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "rejected-native-timer-year", ActorPlayerID: "player-a", Type: "unsupported-native-timer-command", Payload: []byte(`{}`)}, state.Rules, fixtureSources()); err == nil {
		t.Fatal("unsupportedcommandaccepted")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("cancelled/rejectedtrialdecrementedtimer")
	}
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := refreshNativePipelineHappiness(&state, inspector, &state.Cities[0], true); err != nil {
		t.Fatal(err)
	}
	if state.Cities[0].NativeEconomy.Happiness != 73 {
		t.Fatal("signednegativeadjustmentnotpreserved")
	}
}

func TestNativeHappinessTimerStrictShapeAndScope(t *testing.T) {
	for _, raw := range []string{`{}`, `{"version":"ctp2-source-happiness-timer-v1"}`, `{"version":"ctp2-source-happiness-timer-v1","remaining":null}`, `{"version":"ctp2-source-happiness-timer-v1","remaining":2147483648}`, `{"version":"ctp2-source-happiness-timer-v1","remaining":0,"extra":1}`, `{"version":"ctp2-source-happiness-timer-v1","remaining":0,"remaining":1}`} {
		var timer NativeHappinessTimer
		if err := json.Unmarshal([]byte(raw), &timer); err == nil {
			t.Fatalf("unclosed native timeraccepted %s", raw)
		}
	}
	scopes := []string{"nation", "unit", "building", "production", "wonder", "report", "fog"}
	for _, scope := range scopes {
		state, runtime := nativePipelineState(t)
		effect := Effect{ID: "bad-scope", Kind: EffectHappiness, Value: 1, NativeTimer: &NativeHappinessTimer{Version: NativeHappinessTimerVersion, Remaining: 1}}
		switch scope {
		case "nation":
			state.Nations[0].Effects = []Effect{effect}
		case "unit":
			state.Units = []Unit{{Effects: []Effect{effect}}}
		case "building":
			state.Cities[0].Buildings = []Building{{Effects: []Effect{effect}}}
		case "production":
			state.Cities[0].Queue = []ProductionItem{{Effects: []Effect{effect}}}
		case "wonder":
			state.Wonders = []Wonder{{Effects: []Effect{effect}}}
		case "report":
			state.Nations[0].CityReports = []CityReport{{Effects: []Effect{effect}}}
		case "fog":
			state.Fog = []FogObservation{{CityEffects: []Effect{effect}}}
		}
		if err := validateNativeHappinessTimerScopes(state, runtime); err == nil {
			t.Fatalf("native timeraccepted noncityscope %s", scope)
		}
	}
	state, runtime := nativePipelineState(t)
	state.Cities[0].Effects = []Effect{{ID: "both-counters", Kind: EffectHappiness, Value: 1, Turns: 1, NativeTimer: &NativeHappinessTimer{Version: NativeHappinessTimerVersion, Remaining: 1}}}
	if err := validateNativeHappinessTimerScopes(state, runtime); err == nil {
		t.Fatal("ambiguouslegacycounteraccepted")
	}
	state.Cities[0].Effects[0].Turns = 0
	state.Cities[0].Effects[0].NativeTimer.Version = "wrong"
	if err := validateNativeHappinessTimerScopes(state, runtime); err == nil {
		t.Fatal("unknowntimerversionaccepted")
	}
}
