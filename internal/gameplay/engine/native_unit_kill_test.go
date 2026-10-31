package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"reflect"
	"strings"
	"testing"
)

func nativeKillState(t *testing.T) State {
	t.Helper()
	state, _ := nativeMaterialState(t, func(rt *rules.RuntimeRules) {
		p := &rules.RuntimeNativeUnitLifecyclePollution{Version: rules.NativeUnitLifecyclePollutionVersion, UnitsSourceHash: strings.Repeat("a", 64), Units: []rules.NativeUnitLifecyclePollution{}}
		for n, unit := range rt.Units {
			p.Units = append(p.Units, rules.NativeUnitLifecyclePollution{ID: unit.ID, SourceIndex: n, DeathPollution: 7, DeathDeclared: true})
		}
		rt.NativeUnitLifecyclePollution = p
	})
	return state
}
func appendNativeMaterialCargo(t *testing.T, state *State, id, carrier string) {
	t.Helper()
	state.Units = append(state.Units, Unit{ID: id, TypeID: "UNIT_WARRIOR", OwnerID: "player-a", TransportID: carrier, Domain: DomainLand, Health: 10, MaxHealth: 10})
	if err := NativePhysicalUnitAppended(state, id); err != nil {
		t.Fatal(err)
	}
}
func TestKillNativeUnitActualRootThenReverseCargoRawDeathAndRetainedLedger(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state := nativeKillState(t)
			for n := range state.Players {
				if state.Players[n].ID == "player-a" {
					state.Players[n].Controller = controller
				}
			}
			state.Units = append(state.Units, Unit{ID: "root", TypeID: "UNIT_WARRIOR", OwnerID: "player-a", TileID: state.Tiles[0].ID, Domain: DomainLand, CargoCapacity: 2, CargoDomains: []string{DomainLand}, Health: 10, MaxHealth: 10})
			if err := NativePhysicalUnitAppended(&state, "root"); err != nil {
				t.Fatal(err)
			}
			appendNativeMaterialCargo(t, &state, "a-child", "root")
			appendNativeMaterialCargo(t, &state, "z-child", "root")
			if err := InitializeNativeLifecycleJournal(&state, "player-a"); err != nil {
				t.Fatal(err)
			}
			cost := state.Nations[0].NativeEconomy.Readiness.Material.Cost
			if cost != 13.5 {
				t.Fatal("cargo births omitted real material support", cost)
			}
			before, _ := CanonicalStateJSON(state)
			if err := KillNativeUnit(context.Background(), &state, "root", NativeUnitDeathDisbanded, ""); err != nil {
				t.Fatal(err)
			}
			if len(state.Units) != 0 || len(state.Armies) != 0 || state.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 || state.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 21 {
				t.Fatal("full source death failed actual effects", state.Units, state.Nations[0].NativeEconomy)
			}
			got := []string{}
			for _, fact := range state.AIObservationTrace.lifecycle {
				if fact.Kind == "unit-removed" {
					got = append(got, fact.OwnBefore[0].UnitID)
				}
			}
			if !reflect.DeepEqual(got, []string{"root", "z-child", "a-child"}) {
				t.Fatal("source ROOT-before-reversecargo not retained", got)
			}
			if err := ValidateState(state); err != nil {
				t.Fatal(err)
			}
			replay, err := DecodeCanonicalStateJSON(before)
			if err != nil {
				t.Fatal(err)
			}
			if err := KillNativeUnit(context.Background(), &replay, "root", NativeUnitDeathDisbanded, ""); err != nil {
				t.Fatal(err)
			}
			actual, _ := CanonicalStateJSON(state)
			again, _ := CanonicalStateJSON(replay)
			if string(actual) != string(again) {
				t.Fatal("full source Kill replay differs")
			}
		})
	}
}
func TestKillNativeUnitWholeClosurePrefixOverflowAndCancellationAtomic(t *testing.T) {
	state := nativeKillState(t)
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	state.Nations[0].NativeEconomy.Ecology.EventHistory[0] = math.MaxInt32 - 6
	before, _ := CanonicalStateJSON(state)
	if err := KillNativeUnit(context.Background(), &state, "unit", NativeUnitDeathDisbanded, ""); err == nil {
		t.Fatal("raw death prefix signed overflow silently wrapped")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("failed death published partial refs/support/pollution")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := KillNativeUnit(ctx, &state, "unit", NativeUnitDeathDisbanded, ""); err == nil {
		t.Fatal("cancelled death accepted")
	}
	after, _ = CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("cancelled death mutated state")
	}
}

func TestNativeReadinessBudgetUsesActualArrayTieReverseAndOnceOnlyLedger(t *testing.T) {
	state := nativeKillState(t)
	appendNativeHealthUnit(t, &state, "z-born-first", "player-a", state.Tiles[0].ID)
	appendNativeHealthUnit(t, &state, "a-born-last", "player-a", state.Tiles[0].ID)
	if err := InitializeNativeLifecycleJournal(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := killNativeReadinessOverBudget(context.Background(), &state, "player-a", 5); err != nil {
		t.Fatal(err)
	}
	ids, err := SourceActorUnitRoster(state, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{"z-born-first"}) {
		t.Fatal("equal cost source last array candidate, not IDsort", ids, err)
	}
	material := state.Nations[0].NativeEconomy.Readiness.Material
	if material.Cost != 4.5 || material.IgnoreUnsupport || state.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 7 {
		t.Fatal("budget predebit+Unsupport double charged or ignored actual death", material)
	}
	if err := ValidateState(state); err != nil {
		t.Fatal(err)
	}
}

func TestNativeReadinessBudgetMissingTransitDoesNotInventFalse(t *testing.T) {
	state := nativeKillState(t)
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	state.Units[0].NativeTransit = nil
	before, _ := CanonicalStateJSON(state)
	if err := killNativeReadinessOverBudget(context.Background(), &state, "player-a", 0); err == nil {
		t.Fatal("missing wormhole history became false")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("unavailable budget published partial ledger")
	}
}

func TestKillNativeUnitOrdinaryDisbandUsesWholeActualSourceKernelBothControllers(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state := nativeKillState(t)
			for n := range state.Players {
				if state.Players[n].ID == "player-a" {
					state.Players[n].Controller = controller
				}
			}
			if controller == ControllerAI {
				var err error
				state, err = InitializeAIOrdinaryBodyHistory(state)
				if err != nil {
					t.Fatal(err)
				}
				state, err = InitializeAIEvidenceVerification(state)
				if err != nil {
					t.Fatal(err)
				}
				state, err = InitializeAIPhysicalBodyHistory(state)
				if err != nil {
					t.Fatal(err)
				}
			}
			appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
			if err := InitializeNativeLifecycleJournal(&state, "player-a"); err != nil {
				t.Fatal(err)
			}
			command := fixtureCommand()
			command.Type = CommandDisband
			command.Payload = []byte(`{"unit_id":"unit"}`)
			next, events, _, err := ApplyContext(context.Background(), state, command, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			if next.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 7 || len(next.Units) != 0 || next.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 {
				t.Fatal("accepted ordinary death bypassed actual source pollution/support", next.Nations[0].NativeEconomy)
			}
			if controller == ControllerAI {
				if len(events) != 1 || events[0].AIObservations == nil || len(events[0].AIObservations.PhysicalBodies) != 1 || !reflect.DeepEqual(events[0].AIObservations.PhysicalBodies[0].RemovedOwnUnitIDs, []string{"unit"}) {
					t.Fatalf("actual source departure omitted full generic removal journal: %+v", events[0].AIObservations)
				}
			}
			if state.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 0 || len(state.Units) != 1 {
				t.Fatal("ordinary trial mutated original")
			}
		})
	}
}
func TestNativeReadinessFirstCityHistoryActualCaptureSurvivesLoss(t *testing.T) {
	state, runtime := nativeMaterialState(t)
	state.Cities = append(state.Cities, City{ID: "city", OwnerID: "player-b", TileID: state.Tiles[0].ID, Population: 1})
	if err := initializeNativeCityEconomy(&state, "city", runtime); err != nil {
		t.Fatal(err)
	}
	city := &state.Cities[0]
	city.OwnerID = "player-a"
	transferNativeCityEconomy(&state, city, runtime, true, "player-b")
	if state.Nations[0].MaxCityCount < 1 {
		t.Fatal("actual receiving first-city callback did not end exemption")
	}
	removeCityByID(&state, "city")
	if state.Nations[0].MaxCityCount < 1 {
		t.Fatal("city loss restored initial source first-city exemption")
	}
}

func TestKillNativeUnitInvalidatesActualNormalQueueAndActiveBindingsBeforeReuse(t *testing.T) {
	state := nativeKillState(t)
	state.Phase.Mode = "simultaneous"
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	if err := InitializeNativeLifecycleJournal(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	command := fixtureCommand()
	command.Type = CommandDisband
	command.Payload = []byte(`{"unit_id":"unit"}`)
	queued, _, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(queued.Policy.Queue) != 1 || queued.Policy.Queue[0].NativePhysicalBinding == nil || len(queued.Units) != 1 || queued.Nations[0].NativeEconomy.Readiness.Material.Cost != 4.5 {
		t.Fatal("queued acceptance mistaken for source death", queued.Policy.Queue)
	}
	entries := queued.AsTurnPolicyState().Queue
	queued.Policy.Queue = nil
	if err := StartNativePhysicalQueueBatch(&queued, entries); err != nil {
		t.Fatal(err)
	}
	if err := KillNativeUnit(context.Background(), &queued, "unit", NativeUnitDeathDisbanded, ""); err != nil {
		t.Fatal(err)
	}
	binding := queued.AIObservationTrace.physicalQueue[nativePhysicalQueueKey{"player-a", command.ID}]
	if binding == nil || binding.Invalidated == nil || binding.Invalidated.Cause != "removed" {
		t.Fatal("actual queue guard survived root departure", binding)
	}
	queued.Units = append(queued.Units, Unit{ID: "unit", TypeID: "UNIT_WARRIOR", OwnerID: "player-a", TileID: queued.Tiles[0].ID, Domain: DomainLand})
	if err := NativePhysicalUnitAppended(&queued, "unit", "actual-test-source-rebirth"); err != nil {
		t.Fatal(err)
	}
	if binding.Invalidated == nil || binding.Invalidated.Cause != "removed" {
		t.Fatal("same ID birth cleared actual old reference invalidation")
	}
}

func TestKillNativeUnitDisabledPollutionNeedsNoIrrelevantRawProfileOrHistory(t *testing.T) {
	state, _ := nativeMaterialState(t, func(rt *rules.RuntimeRules) { rt.PollutionDisabled = true })
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	state.Nations[0].NativeEconomy.Ecology = nil
	if err := KillNativeUnit(context.Background(), &state, "unit", NativeUnitDeathDisbanded, ""); err != nil {
		t.Fatal("actual disabled branch demanded unused raw death metadata", err)
	}
	if len(state.Units) != 0 || state.Nations[0].NativeEconomy.Ecology != nil {
		t.Fatal("disabled death invented pollution history or failed actual removal")
	}
}
