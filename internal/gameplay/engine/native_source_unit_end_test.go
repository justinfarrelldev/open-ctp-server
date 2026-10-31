package engine

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// UnitData::EndTurn3351–3425, not the later ResetMovement. This is actual
// canonical shared-unit callback acceptance, NOT completed event-graph proof.
func nativeUnitEndState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"), "ctp2_data/default/gamedata/Const.txt"))
	if err != nil {
		t.Fatal(err)
	}
	constants, err := rules.CompileNativeTurnConstants(raw)
	if err != nil {
		t.Fatal(err)
	}
	return nativeUnitEndStateWithConstants(t, constants)
}
func nativeEndFirstMove(v bool) *bool { return &v }

func nativeUnitEndStateWithConstants(t *testing.T, constants *rules.RuntimeNativeTurnConstants) (State, *rules.RuntimeRules) {
	t.Helper()
	state, _ := nativePhysicalWorldState(t, func(_ *State, rt *rules.RuntimeRules) {
		raw, err := os.ReadFile(filepath.Join(os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"), "ctp2_data/default/gamedata/Units.txt"))
		if err != nil {
			t.Fatal(err)
		}
		traits, err := rules.CompileNativeUnitHealth(raw)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]rules.RuntimeNativeUnitHealth{}
		for _, p := range traits {
			byID[p.UnitID] = p
		}
		for n := range rt.Units {
			p := byID[rt.Units[n].ID]
			rt.Units[n].NativeHealth = &p
		}
		rt.NativeUnitHealthVersion = rules.NativeUnitHealthVersion
		rt.NativeTurnConstants = constants
		rt.NativeNuclearAttack, err = rules.CompileNativeNuclearAttackPolicy([]byte("NON_SPACE_FUEL_COST 100"))
		if err != nil {
			t.Fatal(err)
		}
		rt.OrderSchemaVersion = rules.OriginalOrderSchemaVersion
		rt.OrderBindingsVersion = ""
		rt.OrderBindings = nil
		rt.Orders = []rules.RuntimeOrderDefinition{{ID: "ORDER_MOVE", SourceIndex: 0, Move: 100, UnitPretest: []string{"None"}, TargetPretest: []string{"MovePosition"}}}
	})
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	return state, rt
}
func TestNativeSourceUnitEndHealsExactFractionOnlyOwnUnmovedNoMovementReset(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, rt := nativeUnitEndState(t)
			for n := range state.Players {
				if state.Players[n].ID == "player-a" {
					state.Players[n].Controller = controller
				}
			}
			nationForID(&state, nationForPlayer(state, "player-a")).Effects = []Effect{{ID: "bonus", Kind: EffectIncreaseHP, Value: 5}}
			appendNativeHealthUnit(t, &state, "own", "player-a", state.Tiles[0].ID)
			appendNativeHealthUnit(t, &state, "other", "player-b", state.Tiles[1].ID)
			state.Units[0].FirstMove = nativeEndFirstMove(true)
			state.Units[0].Movement = 73
			if err := SetNativeUnitHealth(&state.Units[0], 10); err != nil {
				t.Fatal(err)
			}
			if err := SetNativeUnitHealth(&state.Units[1], .5); err != nil {
				t.Fatal(err)
			}
			beforeRNG := append([]RNGDomainState(nil), state.RNG...)
			if err := endNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
				t.Fatal(err)
			}
			own, _ := unitByID(state, "own")
			other, _ := unitByID(state, "other")
			if own.NativeHealth.Current != 11.5 || own.Health != 12 || own.Movement != 73 || other.NativeHealth.Current != .5 || !reflect.DeepEqual(state.RNG, beforeRNG) {
				t.Fatal("end callback rounded HP/reset MP/touched foreign/RNG", state.Units)
			}
			own.FirstMove = nativeEndFirstMove(false)
			if err := endNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
				t.Fatal(err)
			}
			own, _ = unitByID(state, "own")
			if own.NativeHealth.Current != 11.5 {
				t.Fatal("moved unit healed", own)
			}
		})
	}
}
func TestNativeSourceUnitEndFuelDebitUnknownDeathAndRealRefuel(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, rt := nativeUnitEndState(t)
			for n := range state.Players {
				if state.Players[n].ID == "player-a" {
					state.Players[n].Controller = controller
				}
			}
			appendNativeHealthUnit(t, &state, "fuel", "player-a", state.Tiles[0].ID)
			u := &state.Units[0]
			u.Effects = []Effect{{ID: "fuel", Kind: EffectNoFuelThenCrash}}
			u.Movement = 299
			u.Fuel = 250
			u.MaxFuel = 1000
			if err := endNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
				t.Fatal(err)
			}
			if state.Units[0].Fuel != 50 || state.Units[0].Movement != 299 {
				t.Fatal("unused MP fuel chronology", state.Units[0])
			}
			state.Units[0].Movement = 100
			if err := endNativeSourceUnits(context.Background(), &state, "player-a", rt); err == nil || len(state.Units)!=1 || state.Units[0].Fuel!=50 {
				t.Fatal("unknown death pollution became physical-only success",err,state.Units)
			}
			ids, err := SourceActorUnitRoster(state, "player-a")
			if err != nil || len(ids) != 1 {
				t.Fatal("unavailable death changed actual source roster", ids, err)
			}
			appendNativeHealthUnit(t, &state, "refuel", "player-a", state.Tiles[0].ID)
			refuel,_:=unitByID(state,"refuel")
			refuel.Effects = []Effect{{ID: "fuel", Kind: EffectNoFuelThenCrash}}
			refuel.Movement = 299
			refuel.Fuel = 1
			refuel.MaxFuel = 1000
			state.Cities = []City{{ID: "real-city", OwnerID: "player-b", TileID: state.Tiles[0].ID, Population: 1}}
			if err := initializeNativeCityEconomy(&state, "real-city", rt); err != nil {
				t.Fatal(err)
			}
			if err := endNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
				t.Fatal(err)
			}
			refuel,_=unitByID(state,"refuel")
			if refuel.Fuel != 1000 || refuel.Movement != 0 {
				t.Fatal("actual CheckForRefuel did not zero MP/refill", refuel)
			}
		})
	}
}
func TestNativeSourceUnitEndMissingFactsProbeAndCancellationPublishNothing(t *testing.T) {
	state, rt := nativeUnitEndState(t)
	appendNativeHealthUnit(t, &state, "own", "player-a", state.Tiles[0].ID)
	if err := SetNativeUnitHealth(&state.Units[0], 1.5); err != nil {
		t.Fatal(err)
	}
	state.Units[0].FirstMove = nativeEndFirstMove(true)
	for _, kind := range []string{"constants", "first-move", "probe", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			trial, err := canonicalClone(state)
			if err != nil {
				t.Fatal(err)
			}
			runtime := *rt
			ctx := context.Background()
			switch kind {
			case "constants":
				runtime.NativeTurnConstants = nil
			case "first-move":
				trial.Units[0].FirstMove = nil
			case "probe":
				trial.NativeSourcePreflight = true
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			before := trial.Units[0]
			beforeHP := before.NativeHealth.Current
			if err := endNativeSourceUnits(ctx, &trial, "player-a", &runtime); err == nil {
				t.Fatal("missing/counterfactual source callback succeeded")
			}
			if trial.Units[0].NativeHealth.Current != beforeHP || trial.Units[0].Movement != before.Movement {
				t.Fatal("rejected source callback published effects")
			}
		})
	}
	raw, _ := CanonicalStateJSON(state)
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(raw, after) {
		t.Fatal("fixture authority changed")
	}
}

func TestNativeSourceUnitEndUnknownDeathPollutionCannotPublishPhysicalRemoval(t *testing.T) {
	state, rt := nativeUnitEndState(t)
	appendNativeHealthUnit(t, &state, "fuel", "player-a", state.Tiles[0].ID)
	state.Units[0].Effects = []Effect{{ID: "fuel", Kind: EffectNoFuelThenCrash}}
	state.Units[0].Movement = 100
	state.Units[0].Fuel = 1
	state.Units[0].MaxFuel = 1000
	if err := endNativeSourceUnits(context.Background(), &state, "player-a", rt); err == nil {
		t.Fatal("unknown raw death pollution became physical-only source death success")
	}
	if len(state.Units) != 1 || state.Units[0].Fuel != 1 {
		t.Fatal("missing death callback published physical removal")
	}
}
