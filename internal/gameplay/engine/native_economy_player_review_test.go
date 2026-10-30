package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestNativeEconomyV2ActualRoundOwnHistoryRestartAndSourceRNG(t *testing.T) {
	state, _ := nativeEconomyV2State(t)
	beforeRNG, _ := json.Marshal(state.RNG)
	recordUnitLossForPeaceMovement(&state, Unit{OwnerID: "player-a", TileID: "a"})
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "native-v2-year", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	afterRNG, _ := json.Marshal(next.RNG)
	if next.Nations[0].NativeEconomy == nil || !next.Nations[0].NativeEconomy.Evaluated || !bytes.Equal(beforeRNG, afterRNG) {
		t.Fatal("ordinary v2 year omitted history or drew synthetic RNG")
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.Nations[0].NativeEconomy.Evaluated {
		t.Fatal("actual player callback lost on restart")
	}
}

func TestNativeEconomyV2FreshLatePlayerAndV1Noop(t *testing.T) {
	old, _ := nativeEconomyState(t)
	before, _ := CanonicalStateJSON(old)
	if err := InitializeNativeEconomyPlayer(&old, "player-a"); err != nil {
		t.Fatal(err)
	}
	after, _ := CanonicalStateJSON(old)
	if !bytes.Equal(before, after) {
		t.Fatal("v1 initialization hook changed frozen bytes")
	}
	state, _ := nativeEconomyV2State(t)
	state.Phase.Turn = 50
	state.Players = append(state.Players, Player{ID: "late-neutral", NationID: "nation-late", Controller: ControllerAI})
	state.Nations = append(state.Nations, Nation{ID: "nation-late"})
	if err := InitializeNativeEconomyPlayer(&state, "late-neutral"); err != nil {
		t.Fatal(err)
	}
	cache := state.Nations[len(state.Nations)-1].NativeEconomy
	if cache.CreatedTurn != 50 || cache.Turn != 50 || cache.Evaluated || cache.RawHomeDefeat != 0 || cache.RawOverseasDefeat != 0 {
		t.Fatal("real late-player constructor did not use actual birth and source initial literals")
	}
	if err := InitializeNativeEconomyPlayer(&state, "late-neutral"); err == nil {
		t.Fatal("repeated constructor silently reset history")
	}
	raw, _ := json.Marshal(cache)
	for _, malformed := range [][]byte{bytes.Replace(raw, []byte(`"raw_home_defeat":0`), []byte(`"raw_home_defeat":null`), 1), bytes.Replace(raw, []byte(`"raw_home_defeat":0`), []byte(`"raw_home_defeat":0,"raw_home_defeat":1`), 1), bytes.Replace(raw, []byte(`"raw_home_defeat":0`), []byte(`"extra":0`), 1)} {
		var target NativeNationEconomyState
		if json.Unmarshal(malformed, &target) == nil {
			t.Fatal("unclosed native player cache admitted")
		}
	}
}
