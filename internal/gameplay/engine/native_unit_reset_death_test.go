package engine

import (
	"bytes"
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func nativeResetMaterialState(t *testing.T, configure ...func(*rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	return nativeMaterialState(t, func(rt *rules.RuntimeRules) {
		raw, err := os.ReadFile(filepath.Join(os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"), "ctp2_data/default/gamedata/Units.txt"))
		if err != nil {
			t.Fatal(err)
		}
		profiles, err := rules.CompileNativeUnitMovement(raw)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]rules.RuntimeNativeUnitMovement{}
		for _, p := range profiles {
			byID[p.UnitID] = p
		}
		for n := range rt.Units {
			p, ok := byID[rt.Units[n].ID]
			if !ok {
				t.Fatal("missing raw movement")
			}
			rt.Units[n].NativeMovement = &p
		}
		rt.NativeUnitMovementVersion = rules.NativeUnitMovementVersion
		rt.NativeUnitResetVersion = rules.NativeUnitResetVersion
		// Explicit raw death capability fixture, not a retail Warrior value claim.
		pollution := &rules.RuntimeNativeUnitLifecyclePollution{Version: rules.NativeUnitLifecyclePollutionVersion, UnitsSourceHash: strings.Repeat("a", 64), Units: []rules.NativeUnitLifecyclePollution{}}
		for n, u := range rt.Units {
			pollution.Units = append(pollution.Units, rules.NativeUnitLifecyclePollution{ID: u.ID, SourceIndex: n, DeathPollution: 7, DeathDeclared: true})
		}
		rt.NativeUnitLifecyclePollution = pollution
		for _, apply := range configure {
			apply(rt)
		}
	})
}

func TestNativeUnitResetDeferredFuelKillUsesActualForwardLogicalPrefix(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, _ := nativeResetMaterialState(t)
			state.Players[0].Controller = controller
			for _, id := range []string{"z-first", "m-middle", "a-last"} {
				appendNativeHealthUnit(t, &state, id, "player-a", state.Tiles[0].ID)
				u := &state.Units[len(state.Units)-1]
				u.Effects = append(u.Effects, Effect{Kind: EffectNoFuelThenCrash})
				u.Fuel = 0
			}
			if err := InitializeNativeLifecycleJournal(&state, "player-a"); err != nil {
				t.Fatal(err)
			}
			before, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			rt, err := runtimeRulesForState(state)
			if err != nil {
				t.Fatal(err)
			}
			if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
				t.Fatal(err)
			}
			if len(state.Units) != 0 || state.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 || state.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 21 {
				t.Fatal("reset deaths lost ledger/pollution", state.Units)
			}
			var removed []string
			for _, fact := range state.AIObservationTrace.lifecycle {
				if fact.Kind == "unit-removed" {
					removed = append(removed, fact.OwnBefore[0].UnitID)
				}
			}
			if !reflect.DeepEqual(removed, []string{"z-first", "m-middle", "a-last"}) {
				t.Fatal("KillList source order/logical prefix changed", removed)
			}
			loaded, err := DecodeCanonicalStateJSON(before)
			if err != nil {
				t.Fatal(err)
			}
			if err := resetNativeSourceUnits(context.Background(), &loaded, "player-a", rt); err != nil {
				t.Fatal(err)
			}
			one, _ := CanonicalStateJSON(state)
			two, _ := CanonicalStateJSON(loaded)
			if !bytes.Equal(one, two) {
				t.Fatal("source reset/death restart differs")
			}
		})
	}
}

func TestNativeUnitResetMissingActualDeathMetadataDoesNotBecomeZero(t *testing.T) {
	state, _ := nativeResetMaterialState(t, func(rt *rules.RuntimeRules) { rt.NativeUnitLifecyclePollution = nil })
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	state.Units[0].Effects = append(state.Units[0].Effects, Effect{Kind: EffectNoFuelThenCrash})
	state.Units[0].Fuel = 0
	if err := SetNativeUnitMovement(&state.Units[0], .5); err != nil {
		t.Fatal(err)
	}
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err == nil {
		t.Fatal("missing death metadata became zero pollution")
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("unavailable death published reset/removal", err)
	}
}

func TestNativeUnitResetRefuelKeepsComputedMovementAndLateFailureRollsBack(t *testing.T) {
	state, _ := nativeResetMaterialState(t)
	state.Units = append(state.Units, Unit{ID: "carrier", TypeID: "UNIT_WARRIOR", OwnerID: "player-a", TileID: state.Tiles[0].ID, Domain: DomainLand, CargoCapacity: 1, CargoDomains: []string{DomainLand}, Health: 10, MaxHealth: 10})
	if err := NativePhysicalUnitAppended(&state, "carrier"); err != nil {
		t.Fatal(err)
	}
	appendNativeMaterialCargo(t, &state, "cargo", "carrier")
	cargo := &state.Units[1]
	cargo.Effects = append(cargo.Effects, Effect{Kind: EffectNoFuelThenCrash})
	cargo.MaxFuel = 300
	cargo.Fuel = 0
	if err := SetNativeUnitMovement(cargo, .25); err != nil {
		t.Fatal(err)
	}
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
		t.Fatal(err)
	}
	cargo, _ = unitByID(state, "cargo")
	if cargo.Fuel != 300 || cargo.NativeMovement.Current != 100 {
		t.Fatal("reset lost post-refuel restored movement", cargo)
	}
	// A genuinely later source death failure occurs AFTER the whole reset
	// cohort. Its signed pollution overflow must roll back every earlier reset.
	appendNativeHealthUnit(t, &state, "late-death", "player-a", state.Tiles[1].ID)
	state.Units[2].Effects = append(state.Units[2].Effects, Effect{Kind: EffectNoFuelThenCrash})
	state.Units[2].Fuel = 0
	state.Nations[0].NativeEconomy.Ecology.EventHistory[0] = math.MaxInt32 - 6
	if err := SetNativeUnitMovement(&state.Units[0], .5); err != nil {
		t.Fatal(err)
	}
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err == nil {
		t.Fatal("late source death overflow admitted")
	}
	after, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) || state.Units[0].NativeMovement.Current != .5 {
		t.Fatal("late reset failure published prefix")
	}
}
