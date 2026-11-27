package engine

import "testing"

func TestMatchedRuinCreatedArmyUsesExactMoveUnitsAndTail(t *testing.T) {
	move := NativeSourceCallbackReference{Actor: "ai", EventActor: "ai", SubjectID: "mover", FrameTurn: 7, PlayerRound: 3, ParticipantInvocation: 5, EventSerial: 13, FrameGeneration: 25, EventKind: NativeSourceEventMoveUnits, Callback: NativeSourceCallbackMoveUnits}
	birth := nativeMatchedRuinArmyBirth{move: move, unitID: "nomads", armyID: "new-army", serial: 14}
	event := NativeSourceEvent{Kind: NativeSourceEventCreatedArmy, Actor: "ai", SubjectID: "new-army", Serial: 14, Turn: 7, PlayerRound: 3}
	if !birth.matches(event) {
		t.Fatal("the actual tail CreatedArmy did not match its MoveUnits producer")
	}
	for _, mutate := range []func(*NativeSourceEvent){
		func(e *NativeSourceEvent) { e.Serial-- },
		func(e *NativeSourceEvent) { e.PlayerRound++ },
		func(e *NativeSourceEvent) { e.Turn++ },
		func(e *NativeSourceEvent) { e.Actor = "other" },
		func(e *NativeSourceEvent) { e.SubjectID = "mover" },
		func(e *NativeSourceEvent) { e.Kind = NativeSourceEventMoveArmy },
	} {
		forged := event
		mutate(&forged)
		if birth.matches(forged) {
			t.Fatalf("unrelated event borrowed the ruin birth: %+v", forged)
		}
	}
	birth.move.Callback = NativeSourceCallbackCheckMoveOrders
	if birth.matches(event) {
		t.Fatal("a later movement callback replaced the physical MoveUnits producer")
	}
}

func TestValidatedRuinSquadBirthArchiveRequiresExactCompletedMove(t *testing.T) {
	move := NativeSourceCallbackReference{Actor: "ai", EventSerial: 20, FrameGeneration: 30, EventKind: NativeSourceEventMoveUnits, Callback: NativeSourceCallbackMoveUnits}
	birth := NativeSourceSquadBirth{RuinMove: &move}
	pass := &NativeSourceMatchingPass{Move: &NativeSourceMatchedMove{Complete: true, Steps: []NativeSourceCallbackReference{{}, {}, move, {}}}}
	work := &NativeSourceSchedulerWork{MatchingHistory: fixtureMatchingHistory(pass)}
	if !nativeSourceRuinSquadBirthHasMove(work, birth) {
		t.Fatal("archived physical move did not join the retained birth")
	}
	undo := editMatchingFixture(t, work.MatchingHistory[0], func(p *NativeSourceMatchingPass) { p.Move.Complete = false })
	if nativeSourceRuinSquadBirthHasMove(work, birth) {
		t.Fatal("incomplete physical move justified a retained birth")
	}
	undo()
	move.EventSerial++
	if nativeSourceRuinSquadBirthHasMove(work, birth) {
		t.Fatal("unrelated physical move justified a retained birth")
	}
}

func TestPendingRuinArmyWaitsForItsOwnCreatedArmy(t *testing.T) {
	index := 0
	move := NativeSourceCallbackReference{Actor: "ai", SubjectID: "mover", EventSerial: 13, FrameTurn: 7, PlayerRound: 3, EventKind: NativeSourceEventMoveUnits, Callback: NativeSourceCallbackMoveUnits}
	birth := &nativeMatchedRuinArmyBirth{move: move, unitID: "nomads", armyID: "new-army", serial: 14}
	event := NativeSourceEvent{Kind: NativeSourceEventCreatedArmy, Actor: "ai", SubjectID: "new-army", Serial: 14, Turn: 7, PlayerRound: 3}
	pass := &NativeSourceMatchingPass{Move: &NativeSourceMatchedMove{ToTileID: "hut", Steps: []NativeSourceCallbackReference{{}, {}, move, {}}, Complete: true}}
	state := State{
		Players: []Player{{ID: "ai", NativeIndex: &index}},
		Units:   []Unit{{ID: "nomads", OwnerID: "ai", ArmyID: "new-army", TileID: "hut", NativeVision: &NativeUnitVision{}}},
		Armies:  []Army{{ID: "new-army", OwnerID: "ai", UnitIDs: []string{"nomads"}, NativeOrders: &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}}},
		NativeSourceTurn: &NativeSourceTurnState{
			Scheduler: &NativeSourceSchedulerState{Slots: []NativeSourceSchedulerSlot{{Work: &NativeSourceSchedulerWork{Matching: pass}}}},
			Events:    &NativeSourceEventFrontier{Queue: []NativeSourceEvent{{Kind: NativeSourceEventProcessMatches, Actor: "ai", Serial: 11, MatchCycle: 1}, event}},
		},
		AIObservationTrace: &aiObservationTrace{matchedRuinArmy: birth},
	}
	if err := nativeSourceCreatedArmyInputs(state, event); err != nil {
		t.Fatal(err)
	}
	roster := nativeSourceMatchArmyRoster(state, "ai", []string{"mover", "new-army"})
	if len(roster) != 1 || roster[0] != "mover" {
		t.Fatalf("ProcessSquadChanges classified the new army before the actual tail: %v", roster)
	}
	state.AIObservationTrace = nil // Saved event and roster are data, not transient ownership.
	if err := nativeSourceCreatedArmyInputs(state, event); err == nil {
		t.Fatal("saved event and roster replaced the original ruin producer")
	}
	if roster := nativeSourceMatchArmyRoster(state, "ai", []string{"mover", "new-army"}); len(roster) != 2 {
		t.Fatalf("unproven army was filtered from the live roster: %v", roster)
	}
}
