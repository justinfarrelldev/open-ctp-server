package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

func TestNativeCityGoodsOrdinarySpecialistsUsePhysicalNotWorkerRadius(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		state := nativeCityGoodsState(t)
		state.Players[0].Controller = controller
		// A population7 city after an all-specialist production collection
		// retains only its radius1 collecting supply; B at distance2 is0.
		state.Cities[0].Population = 7
		state.Cities[0].Specialists = map[string]int{"POP_SCIENTIST": 7}
		command := fixtureCommand()
		command.Type = CommandSetSpecialists
		command.Payload = []byte(`{"city_id":"home","specialists":{"POP_SCIENTIST":6}}`)
		next, _, _, err := ApplyContext(context.Background(), state, command, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(controller, err)
		}
		rows, err := OwnNativeCityGoods(next, "home", "player-a")
		if err != nil || rows[1].Collecting != 1 {
			t.Fatal("actual specialist adjustment did not collect physical radius", controller, rows, err)
		}
		inspector, err := NewNativeEconomicInspector(next)
		if err != nil {
			t.Fatal(err)
		}
		production, err := inspector.collectGoods(context.Background(), next.Cities[0], 1)
		if err != nil {
			t.Fatal(err)
		}
		if production.Resources[1].Collecting != 0 {
			t.Fatal("test did not distinguish physical size from partial worker ring", production)
		}
		raw, err := CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		restored, err := DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		rows, err = OwnNativeCityGoods(restored, "home", "player-a")
		if err != nil || rows[1].Collecting != 1 {
			t.Fatal("specialist counter restart", rows, err)
		}
		original, err := OwnNativeCityGoods(state, "home", "player-a")
		if err != nil || original[1].Collecting != 0 || state.Cities[0].Specialists["POP_SCIENTIST"] != 7 {
			t.Fatal("ordinary specialist callback mutated caller")
		}
	}
}

func TestNativeCityGoodsSpecialistsContextAndProbeNeverPublish(t *testing.T) {
	for _, probe := range []bool{false, true} {
		state := nativeCityGoodsState(t)
		state.NativeSourcePreflight = probe
		rt, err := runtimeRulesForState(state)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		if !probe {
			cancel()
		}
		defer cancel()
		before, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if err := setSpecialistsContext(ctx, &state, "player-a", SetSpecialistsPayload{CityID: "home", Specialists: map[string]int{"POP_SCIENTIST": 1}}, rt); err == nil {
			t.Fatal("canceled/probe specialist source callback succeeded", probe)
		}
		after, err := json.Marshal(state)
		if err != nil || !bytes.Equal(before, after) || state.NativeSourcePreflight != probe {
			t.Fatal("rejected specialist callback published", probe, err)
		}
	}
}

func TestNativeCityGoodsMetadataAloneDoesNotActivateSourceSpecialists(t *testing.T) {
	state := task10State()
	state.Cities = []City{{ID: "legacy", OwnerID: "player-a", TileID: "a", Population: 3}}
	native := nativeCityGoodsState(t)
	rt, err := runtimeRulesForState(native)
	if err != nil {
		t.Fatal(err)
	}
	rt.NativeEconomy = nil
	if err := setSpecialistsContext(context.Background(), &state, "player-a", SetSpecialistsPayload{CityID: state.Cities[0].ID, Specialists: map[string]int{"POP_SCIENTIST": 1}}, rt); err != nil {
		t.Fatal("goods metadata activated unavailable native city mechanics", err)
	}
	if state.Cities[0].NativeEconomy != nil {
		t.Fatal("metadata-only pin hydrated native city")
	}
}

func TestNativeCityGoodsSpecialistsRejectMissingSupplyWithoutPartialChanges(t *testing.T) {
	state := nativeCityGoodsState(t)
	state.Cities[0].NativeEconomy.Goods = nil
	command := fixtureCommand()
	command.Type = CommandSetSpecialists
	command.Payload = []byte(`{"city_id":"home","specialists":{"POP_SCIENTIST":1}}`)
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, events, _, err := ApplyContext(context.Background(), state, command, state.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("missing source supply silently reconstructed")
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("rejected specialist update published")
	}
}
