package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeGaiaEndBodyAcceptsOnlyWinningPlayerEnd(t *testing.T) {
	ref := NativeSourceCallbackReference{Actor: "owner", EventActor: "owner", EventKind: NativeSourceEventEndTurn, Callback: NativeSourceCallbackPlayerEnd, PlayerRound: 9}
	state := State{Players: []Player{{ID: "owner", NationID: "n"}}, Nations: []Nation{{ID: "n", NativeEconomy: &NativeNationEconomyState{TurnFlags: &NativePlayerTurnFlags{LastEnd: &ref, IsTurnOver: true}, Gaia: &NativeGaiaControllerState{CompletedTurn: 9}}}}, NativeSourceTurn: &NativeSourceTurnState{Director: &NativeSourceDirectorState{GameActions: &NativeSourceGameActions{}}, Events: &NativeSourceEventFrontier{SelectedActor: "owner"}}}
	endGame(&state, "owner", nativeGaiaVictory)
	admitted := &NativeParticipantProgressAdmission{disposition: NativeParticipantPolicyProposeBody, origin: &nativeParticipantProgressOrigin{scope: NativeParticipantProgressRequest{Command: Command{Type: CommandPass}, SourceCallback: &ref}}}
	if err := finishNativeSourceEndBody(state, admitted, EventTerminal); err != nil {
		t.Fatal(err)
	}
	state.Terminal.WinningPlayerID = "other"
	if err := finishNativeSourceEndBody(state, admitted, EventTerminal); err == nil {
		t.Fatal("admitted another player's Gaia result")
	}
}

func TestTerminalDropsUnexecutedPolicyWork(t *testing.T) {
	state := State{Policy: TurnPolicyState{Queue: []TurnPolicyCommand{{CommandID: "queued"}}, EarlyEnds: []string{"ready"}, Deadline: &TurnPolicyDeadline{PlayerID: "ready"}}}
	state.NativeSourceTurn = &NativeSourceTurnState{Scheduler: &NativeSourceSchedulerState{Slots: []NativeSourceSchedulerSlot{{Work: &NativeSourceSchedulerWork{}, Goals: []NativeSourceGoal{{Sequence: 7}}}}}}
	setTerminal(&state, "winner", nativeGaiaVictory)
	slot := state.NativeSourceTurn.Scheduler.Slots[0]
	if slot.Work != nil || len(slot.Goals) != 0 || len(slot.NewGoals) != 0 {
		t.Fatal("terminal retained active scheduler work")
	}
	if len(state.Policy.Queue) != 0 || len(state.Policy.EarlyEnds) != 0 || state.Policy.Deadline != nil {
		t.Fatal("terminal retained executable policy work")
	}
}

func TestWorldUnionResolutionHasNoCallerVerdict(t *testing.T) {
	const kind = CommandResolveWorldUnion
	if _, err := NormalizeNativeSourceBodyPayload(kind, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := NormalizeNativeSourceBodyPayload(kind, []byte(`{"winner":"self"}`)); err == nil {
		t.Fatal("caller supplied a verdict")
	}
}

func TestWorldUnionBeginRetiresQueuedTailsWithoutConsumingThem(t *testing.T) {
	_, catalog := observedGovernorTradeFixture(t)
	state, r := nativeSourceTradeCitiesFixture(t, func(r *rules.RuntimeRules) {
		r.NativeController, r.NativePersonalities = catalog.NativeController, catalog.NativePersonalities
		r.DiplomaticCommandsVersion, r.NativeDiplomaticParticipantVersion, r.NativePlayerContactsVersion = catalog.DiplomaticCommandsVersion, catalog.NativeDiplomaticParticipantVersion, catalog.NativePlayerContactsVersion
		var err error
		r.NativeWorldUnion, err = rules.CompileNativeWorldUnion([]byte(`ENDGAME_WORLD_UNION {
MinCoverage 0.5
TurnsToActivate 1
}`))
		if err != nil {
			t.Fatal(err)
		}
	})
	// This is the callback seam, not a simulation of treaty negotiations. Both
	// physical city arrays are real; the larger participant leads the coalition.
	city, _ := cityByID(state, "source")
	city.Population = 4
	ensureRelation(&state, tradeActor, tradeReceiver).Contact = true
	id, err := NativeDiplomaticProposalID(1, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := proposeNativeAgreement(&state, Command{Type: CommandProposeAgreement, ActorPlayerID: tradeActor, Payload: []byte(`{"proposal_id":"` + id + `","target_player_id":"destination-owner","kind":"alliance"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := respondNativeAgreement(&state, Command{Type: CommandRespondAgreement, ActorPlayerID: tradeReceiver, Payload: []byte(`{"proposal_id":"` + id + `","accept":true}`)}); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&state); err != nil {
		t.Fatal(err)
	}
	// Supply the pre-existing clock as a retained callback receipt. The ordinary
	// request below must re-evaluate both ownership and population when due.
	row := nativeDiplomaticParticipantFor(&state, tradeActor)
	for _, kind := range []NativeSourceCallbackKind{NativeSourceCallbackDiplomatWorldUnion, NativeSourceCallbackDiplomatAgreements, NativeSourceCallbackDiplomatWorldUnion} {
		if err := enterNativeSourceCallback(&state, kind); err != nil {
			t.Fatal(err)
		}
		ref, err := CurrentNativeSourceCallbackReference(state, tradeActor, kind)
		if err != nil {
			t.Fatal(err)
		}
		if kind == NativeSourceCallbackDiplomatAgreements {
			row.LastAgreementCheck = &ref
		} else if row.WorldUnion.LastCheck == nil {
			row.WorldUnion.LastCheck = &ref
		}
	}
	row.WorldUnion.CompletionRound = 1
	before := state.NativeSourceTurn.Events.Consumed
	session := nativeSourceResolutionSession{ctx: context.Background(), state: &state, runtime: r, actor: tradeActor, purpose: nativeParticipantExecute}
	session.processing = true
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventNextStrategicState, Actor: tradeActor}); err != nil {
		t.Fatal(err)
	}
	queued := len(state.NativeSourceTurn.Events.Queue)
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	var digest string
	for _, start := range []State{state, restarted} {
		command := Command{SchemaVersion: CommandSchemaV1, ActorPlayerID: tradeActor, ID: "human-begin", Type: CommandPass}
		next, events, _, err := Apply(start, command, start.Rules, fixtureSources())
		if err != nil || len(events) != 1 || events[0].Type != EventTerminal || events[0].CommandID != command.ID {
			t.Fatal(events, err)
		}
		hash, err := GameplayArtifactHash(next, events)
		if err != nil || digest != "" && digest != hash || start.RetailRNG == nil || *start.RetailRNG != *next.RetailRNG {
			t.Fatal("replay/RNG mismatch", err)
		}
		digest, state = hash, next
	}
	f := state.NativeSourceTurn.Events
	if state.Terminal.WinningPlayerID != tradeActor || state.Victory.Reason != nativeWorldUnionVictory || f.Current != nil || len(f.Queue) != 0 || f.Consumed != before+1 || f.TerminalCancelled != uint64(queued) {
		t.Fatalf("incomplete terminal: %+v %+v", state.Terminal, f)
	}
	if _, err := CanonicalStateJSON(state); err != nil {
		t.Fatal(err)
	}
}

func TestOwnerEndCancelsSourceWorkWithoutInventingCompletedEvents(t *testing.T) {
	s := State{NativeSourceTurn: &NativeSourceTurnState{Generation: 7, Actor: "a", Events: &NativeSourceEventFrontier{SelectedActor: "a", Current: &NativeSourceEvent{Serial: 1}, Queue: []NativeSourceEvent{{Serial: 2}}, NextSerial: 3}, Director: &NativeSourceDirectorState{GameActions: &NativeSourceGameActions{Count: 1}}}}
	if err := endOwnerGame(&s, "a"); err != nil {
		t.Fatal(err)
	}
	f := s.NativeSourceTurn.Events
	if !s.Terminal.Ended || f.Consumed != 0 || f.TerminalCancelled != 2 || f.Current != nil || len(f.Queue) != 0 || s.NativeSourceTurn.Director.GameActions.Count != 0 {
		t.Fatal("owner end left executable work", f)
	}
}
