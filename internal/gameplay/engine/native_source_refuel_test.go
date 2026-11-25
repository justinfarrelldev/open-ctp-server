package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceRefuelArrivalChecksActualOrdinaryFuelAndMovement(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*State)
		want   bool
	}{
		{name: "ready owned airport", want: true},
		{name: "flat airport flag is not an applicable effect", change: func(s *State) { s.Tiles[1].Terrain = "TERRAIN_OCEAN" }},
		{name: "foreign airport", change: func(s *State) { s.Overlays[0].OwnerID = "player-b" }},
		{name: "unfinished airport", change: func(s *State) { s.Overlays[0].Remaining = 1 }},
		{name: "occupied airport", change: func(s *State) { s.Units = append(s.Units, Unit{TileID: "t1", OwnerID: "player-b"}) }},
		{name: "first move overrun", change: func(s *State) {
			if err := SetNativeUnitMovement(&s.Units[0], 99); err != nil {
				panic(err)
			}
			first := true
			s.Units[0].FirstMove = &first
		}},
		{name: "debit would not trigger physical refill", change: func(s *State) { s.Units[0].Fuel = 101 }},
		{name: "missing actual fuel crash effect", change: func(s *State) { s.Units[0].Effects = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := nativeRefuelCurrentEffectFixture(t)
			s.Tiles[1].Terrain = TerrainPlains
			s.Units[0].NativeMovement = &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 300.5}
			if tc.change != nil {
				tc.change(&s)
			}
			runtime, err := runtimeRulesForState(s)
			if err != nil {
				t.Fatal(err)
			}
			unit := s.Units[0]
			offer, err := nativeSourceLockedRefuelArrival(s, unit.OwnerID, unit, runtime)
			if err != nil || (offer != nil) != tc.want {
				t.Fatalf("offer=%+v err=%v", offer, err)
			}
			if offer == nil {
				return
			}
			if err := offer.verifyArrival(unit); err == nil {
				t.Fatal("planned movement accepted as actual arrival")
			}
			if err := moveUnitContext(context.Background(), &s, unit.OwnerID, moveUnitPayload{UnitID: offer.UnitID, Path: []string{offer.to}}, runtime); err != nil {
				t.Fatal(err)
			}
			arrived := s.Units[0]
			if err := offer.verifyArrival(arrived); err != nil || arrived.TileID != "t1" || arrived.NativeMovement.Current != 200.5 || arrived.Fuel != 1000 {
				t.Fatalf("ordinary move did not perform exact debit/refill: %+v %v", arrived, err)
			}
		})
	}
}

func nativeSourceRefuelSightFixture(t *testing.T) State {
	t.Helper()
	s := nativeRefuelCurrentEffectFixture(t)
	s.Tiles[1].Terrain = TerrainPlains
	s.Units[0].NativeMovement = &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 300}
	s.Units[0].Effects = []Effect{{Kind: EffectNoFuelThenCrash}}
	viewer := 1
	s.Players[0].NativeIndex = &viewer
	s.NativeSourceTurn = &NativeSourceTurnState{Version: rules.NativeTurnLifecycleVersion, RulesHash: s.Rules.ContentHash, Events: &NativeSourceEventFrontier{}}
	return s
}

func TestNativeSourceRefuelObservationDoesNotDiscloseHiddenOccupancyOrZOC(t *testing.T) {
	for _, tc := range []struct {
		name, tileID string
		zoc          bool
	}{
		{name: "airport occupant", tileID: "t1"},
		{name: "adjacent ZOC", tileID: "t2", zoc: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := nativeSourceRefuelSightFixture(t)
			unit := s.Units[0]
			runtime, err := runtimeRulesForState(s)
			if err != nil {
				t.Fatal(err)
			}
			runtime.Movement.ZOCStopsPath = true
			observed, err := nativeSourceObservedRefuelArrival(s, unit.OwnerID, unit, runtime)
			if err != nil || observed == nil {
				t.Fatalf("unobstructed observation: offer=%+v err=%v", observed, err)
			}
			blocker := Unit{ID: "blocker", TileID: tc.tileID, OwnerID: "player-b", ZOC: tc.zoc, NativeVision: &NativeUnitVision{Version: nativeUnitVisionVersion}}
			s.Units = append(s.Units, blocker)
			unchanged, err := nativeSourceObservedRefuelArrival(s, unit.OwnerID, unit, runtime)
			if err != nil || unchanged == nil || *unchanged != *observed {
				t.Fatalf("hidden blocker changed the observation: offer=%+v err=%v", unchanged, err)
			}
			if err := observed.requireLockedArrival(s, unit.OwnerID, runtime); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
				t.Fatalf("locked arrival ignored the blocker: %v", err)
			}
			blocker.NativeVision.Direct = 1 << uint(*s.Players[0].NativeIndex)
			if visible, err := nativeSourceObservedRefuelArrival(s, unit.OwnerID, unit, runtime); err != nil || visible != nil {
				t.Fatalf("visible blocker did not affect the observation: offer=%+v err=%v", visible, err)
			}
		})
	}
}

func TestNativeSourceRefuelLockedArrivalVetoesUnjoinedCheckActiveDefenders(t *testing.T) {
	s := nativeSourceRefuelSightFixture(t)
	unit := s.Units[0]
	runtime, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	runtime.Units = append([]rules.RuntimeUnitDefinition{{ID: "INTERCEPTOR", ActiveDefenseRange: 2}}, runtime.Units...)
	// Not on either endpoint and neither an occupant nor a ZOC source. The
	// pinned defense range still matters even when its unit mirror is zero.
	observed, err := nativeSourceObservedRefuelArrival(s, unit.OwnerID, unit, runtime)
	if err != nil || observed == nil {
		t.Fatalf("uncontested observation: offer=%+v err=%v", observed, err)
	}
	s.Units = append(s.Units, Unit{ID: "interceptor", TypeID: "INTERCEPTOR", OwnerID: "player-b", TileID: "t2", Health: 10, Effects: []Effect{{Kind: EffectDefendAir}}, NativeVision: &NativeUnitVision{Version: nativeUnitVisionVersion}})
	if err := observed.requireLockedArrival(s, unit.OwnerID, runtime); err != nil {
		t.Fatalf("neutral unit should not intercept: %v", err)
	}
	s.Policy.Wars = []TurnPolicyWar{{A: unit.OwnerID, B: "player-b"}}
	if unchanged, err := nativeSourceObservedRefuelArrival(s, unit.OwnerID, unit, runtime); err != nil || unchanged == nil || *unchanged != *observed {
		t.Fatalf("hidden interceptor changed the observation: offer=%+v err=%v", unchanged, err)
	}
	if err := observed.requireLockedArrival(s, unit.OwnerID, runtime); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("locked arrival crossed unjoined active defense: %v", err)
	}
	s.Units[1].UsedActiveDefense = true
	if err := observed.requireLockedArrival(s, unit.OwnerID, runtime); err != nil {
		t.Fatalf("spent active defense should not intercept: %v", err)
	}
	s.Units[1].UsedActiveDefense = false
	runtime.Units[0].ActiveDefenseRange = 0
	if err := observed.requireLockedArrival(s, unit.OwnerID, runtime); err != nil {
		t.Fatalf("unit without active-defense range should not intercept: %v", err)
	}
}

func TestNativeSourceRefuelMoveEventRequiresExactLiveOpportunity(t *testing.T) {
	ref := NativeSourceCallbackReference{Callback: NativeSourceCallbackMatchResources, Actor: "own", EventSerial: 31, FrameGeneration: 39}
	command := Command{Type: CommandMoveUnit, ActorPlayerID: "own", ID: NativeSourceRefuelCommandID(ref)}
	s := nativeSourceResolutionSession{actor: "own", command: &command, refuelMove: nativeSourceRefuelMove{ref: ref, offer: nativeSourceRefuelOffer{NativeSourceRefuelOpportunity: NativeSourceRefuelOpportunity{ArmyID: "flight", UnitID: "aircraft"}}, step: 4, nextSerial: 35}}
	event := NativeSourceEvent{Kind: NativeSourceEventMoveUnits, Callback: NativeSourceCallbackCheckMoveOrders, Actor: "own", SubjectID: "flight", Serial: 35}
	if err := s.nativeSourceRefuelMoveEventInputs(event); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*NativeSourceEvent){
		func(e *NativeSourceEvent) { e.Callback = NativeSourceCallbackMoveUnits },
		func(e *NativeSourceEvent) { e.Serial-- },
		func(e *NativeSourceEvent) { e.Kind = NativeSourceEventMoveArmy },
		func(e *NativeSourceEvent) { e.Actor = "other" },
		func(e *NativeSourceEvent) { e.SubjectID = "other-flight" },
	} {
		wrong := event
		mutate(&wrong)
		if err := s.nativeSourceRefuelMoveEventInputs(wrong); err == nil {
			t.Fatalf("rebound or repeated event admitted: %+v", wrong)
		}
	}
	s.refuelMove.complete = true
	if err := s.nativeSourceRefuelMoveEventInputs(event); err == nil {
		t.Fatal("completed opportunity could replay its movement callback")
	}
	s.refuelMove.complete, s.refuelMove.step, s.refuelMove.nextSerial = false, 2, 34
	finish := NativeSourceEvent{Kind: NativeSourceEventFinishMove, Actor: "own", SubjectID: "flight", Serial: 34}
	if err := s.nativeSourceMoveEventInputs(finish); err != nil {
		t.Fatal("live source FinishMove did not bind", err)
	}
	bypass := finish
	bypass.Kind = NativeSourceEventMoveUnits
	if err := s.nativeSourceMoveEventInputs(bypass); err == nil {
		t.Fatal("MoveUnits skipped the required FinishMove")
	}
}
