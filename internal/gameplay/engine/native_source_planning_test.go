package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceHybridPlanningReplayEndsSelectedHumanAndQueuesConflictBegin(t *testing.T) {
	state := nativeSourcePlanningHandoffFixture(t)
	sources := fixtureSources()
	initialConsumed := state.NativeSourceTurn.Events.Consumed
	apply := func(actor, id, kind string, payload []byte) []Event {
		t.Helper()
		next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ActorPlayerID: actor, ID: id, Type: kind, Payload: payload}, state.Rules, sources)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		state = next
		return events
	}
	move := []byte(`{"unit_id":"mover","path":["t1"]}`)
	apply("planner", "move", CommandMoveUnit, move)
	apply("planner", "invalidated-by-move", CommandMoveUnit, move)
	if state.Units[0].TileID != "t0" || len(state.Policy.Queue) != 2 || state.Policy.Queue[0].NativePhysicalBinding == nil || state.Policy.Queue[1].NativePhysicalBinding == nil {
		t.Fatal("ordinary queue bindings were not retained before resolution")
	}
	apply("planner", "selected-early-end", CommandRoundComplete, nil)
	apply("conflict-first", "other-early-end", CommandRoundComplete, nil)
	if state.NativeSourceTurn.Events.Consumed != initialConsumed || nationForID(&state, "nation-planner").NativeEconomy.TurnFlags.LastEnd != nil {
		t.Fatal("an accepted early-end intent executed the source End prematurely")
	}
	events := apply("conflict-peer", "resolve", CommandRoundComplete, nil)
	if len(events) != 1 || events[0].Type != "turn.resolved" || events[0].ActorPlayerID != "conflict-peer" || events[0].CommandID != "resolve" || state.Units[0].TileID != "t1" || len(state.Policy.Queue) != 0 || len(state.Policy.EarlyEnds) != 0 {
		t.Fatalf("ordinary replay or receipt changed: %+v", events)
	}
	if batch := events[0].AIObservations; batch == nil || len(batch.Lifecycle) != 1 || batch.Lifecycle[0].Turn != 1 || batch.Lifecycle[0].Kind != "unit-changed" {
		t.Fatalf("successful replay did not retain its old-year body history: %+v", batch)
	}
	if len(state.Notifications) != 1 || state.Notifications[0].Kind != "order.rejected" || state.Notifications[0].CommandID != "invalidated-by-move" || state.Notifications[0].Turn != 1 {
		t.Fatalf("failed replay did not retain its old-year rejection: %+v", state.Notifications)
	}
	if state.Policy.Stage != turns.StageConflict || state.Phase.Turn != 1 || state.Phase.ResolutionLocked || state.AsTurnPolicyState().ActivePlayer() != "conflict-first" {
		t.Fatal("same-year hybrid handoff did not publish the conflict boundary")
	}
	oldPlayer := nationForID(&state, "nation-planner").NativeEconomy
	if flags := oldPlayer.TurnFlags; !flags.IsTurnOver || flags.LastEnd == nil || flags.LastEnd.EventKind != NativeSourceEventEndTurn || flags.LastEnd.Actor != "planner" || flags.LastEnd.FrameTurn != 1 || !oldPlayer.Ecology.Ended {
		t.Fatalf("actual selected Player.EndTurn did not run: %+v", flags)
	}
	frontier := state.NativeSourceTurn.Events
	if frontier.SelectedActor != "conflict-first" || frontier.Current != nil || frontier.Consumed != initialConsumed+1 || len(frontier.Queue) != 1 {
		t.Fatalf("source End did not hand off at its authentic frontier: %+v", frontier)
	}
	begin := frontier.Queue[0]
	if begin.Kind != NativeSourceEventBeginTurn || begin.Actor != "conflict-first" || begin.Turn != 1 || begin.PlayerRound != 1 || *nationForID(&state, "nation-conflict-first").NativeParticipant.SourceRound != 0 {
		t.Fatalf("next Begin was skipped or its round advanced without entry: %+v", begin)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&resumed); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(resumed, "conflict-first", NativeSourceCallbackPlayerBegin)
	if err != nil || ref.EventSerial != begin.Serial || ref.PlayerRound != 1 || ref.FrameTurn != 1 {
		t.Fatalf("handoff did not retain a callable Begin after reload: %+v (%v)", ref, err)
	}
}

func TestNativeSourcePlanningReplayRunsStartNewYearBeforeNeutralBegin(t *testing.T) {
	for _, mode := range []string{turns.ModeSimultaneous, turns.ModeHybrid} {
		t.Run(mode, func(t *testing.T) {
			state := nativeSourcePlanningFixture(t, []string{"planner"}, true)
			state.Phase.Mode = mode
			sources := fixtureSources()
			consumed := state.NativeSourceTurn.Events.Consumed
			apply := func(id, kind string, payload []byte) []Event {
				t.Helper()
				next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ActorPlayerID: "planner", ID: id, Type: kind, Payload: payload}, state.Rules, sources)
				if err != nil {
					t.Fatalf("%s: %v", id, err)
				}
				state = next
				return events
			}
			move := []byte(`{"unit_id":"mover","path":["t1"]}`)
			apply("move", CommandMoveUnit, move)
			apply("invalidated", CommandMoveUnit, move)
			events := apply("human-ready", CommandRoundComplete, nil)
			if len(events) != 1 || events[0].Type != "turn.resolved" || events[0].CommandID != "human-ready" || events[0].ActorPlayerID != "planner" || events[0].Sequence != 3 {
				t.Fatalf("closeout must publish only its original receipt: %+v", events)
			}
			if batch := events[0].AIObservations; batch == nil || len(batch.Lifecycle) != 1 || batch.Lifecycle[0].Turn != 1 || state.Units[0].TileID != "t1" {
				t.Fatalf("ordinary replay lost its old-year chronology: %+v", batch)
			}
			if len(state.Notifications) != 1 || state.Notifications[0].Kind != "order.rejected" || state.Notifications[0].CommandID != "invalidated" || state.Notifications[0].Turn != 1 {
				t.Fatalf("rejection lost its old-year chronology: %+v", state.Notifications)
			}
			if state.Phase.Turn != 1 || state.Phase.ResolutionLocked || state.Policy.Stage != turns.StagePlanning || len(state.Policy.Queue)+len(state.Policy.EarlyEnds) != 0 || state.AsTurnPolicyState().ActivePlayer() != "neutral" || state.Policy.Recalculations != 0 {
				t.Fatalf("neutral source turn is still owed before the next planning year: %+v %+v", state.Phase, state.Policy)
			}
			frontier := state.NativeSourceTurn.Events
			end := nationForID(&state, "nation-planner").NativeEconomy.TurnFlags.LastEnd
			annual := state.Pollution.Native.SourceEnd
			if end == nil || annual == nil || end.Actor != "planner" || end.FrameTurn != 1 || annual.EventSerial != end.EventSerial || annual.Callback != NativeSourceCallbackStartNewYear || annual.Actor != "neutral" || annual.PlayerRound != 0 || state.Pollution.Native.EndTurn != 1 {
				t.Fatalf("annual callback must follow the actual human End in the same event: %+v %+v", end, annual)
			}
			if frontier.SelectedActor != "neutral" || frontier.Current != nil || frontier.Consumed != consumed+1 || len(frontier.Queue) != 1 {
				t.Fatalf("invalid neutral Begin frontier: %+v", frontier)
			}
			begin := frontier.Queue[0]
			if begin.Kind != NativeSourceEventBeginTurn || begin.Actor != "neutral" || begin.PlayerRound != 1 || begin.Turn != 1 || begin.Serial <= annual.EventSerial || *nationForID(&state, "nation-barbarian").NativeParticipant.SourceRound != 0 {
				t.Fatalf("neutral Begin was omitted or advanced without entry: %+v", begin)
			}
			raw, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			state, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			for _, command := range []Command{
				{ActorPlayerID: "planner", Type: CommandRoundComplete},
				{ActorPlayerID: "planner", Type: CommandNoop},
				{ActorPlayerID: "neutral", Type: CommandPass},
			} {
				command.SchemaVersion, command.ID = CommandSchemaV1, "not-an-admitted-neutral-body"
				_, events, _, err := Apply(state, command, state.Rules, sources)
				if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || len(events) != 0 {
					t.Fatalf("ordinary planning or unbound PASS crossed neutral's frontier: %s %v %v", command.Type, err, events)
				}
			}
			if err := beginNativeSourceEvent(&state); err != nil {
				t.Fatal(err)
			}
			ref, err := CurrentNativeSourceCallbackReference(state, "neutral", NativeSourceCallbackPlayerBegin)
			if err != nil || ref.EventSerial != begin.Serial || ref.PlayerRound != 1 {
				t.Fatalf("source Begin cannot resume after reload: %+v %v", ref, err)
			}
		})
	}
}

func TestNativeSourcePlanningReplayScoreTerminalUsesOriginalCloseoutReceipt(t *testing.T) {
	state := nativeSourcePlanningFixture(t, []string{"planner"}, true, func(runtime *rules.RuntimeRules) {
		runtime.DifficultyEffects().Score = &rules.DifficultyScoreFactors{CitiesRecaptured: 50}
		runtime.NativeTurnConstants.NewYear.EarlyWarningYear = 2100
		runtime.NativeTurnConstants.NewYear.EndYear = 2100
		var err error
		runtime.CombatModifierAbsence, err = rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) { return []byte(sourceYearWarningScript), nil })
		if err != nil {
			t.Fatal(err)
		}
	})
	next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "human-close", ActorPlayerID: "planner", Type: CommandRoundComplete}, state.Rules, fixtureSources())
	if err != nil || len(events) != 1 || events[0].Type != EventTerminal || events[0].ActorPlayerID != "planner" || events[0].CommandID != "human-close" || !bytes.Equal(events[0].Payload, terminalPayload(&next)) {
		t.Fatalf("the actual score deadline did not use the original receipt: %v %v", err, events)
	}
	frontier := next.NativeSourceTurn.Events
	if !next.Terminal.Ended || next.Terminal.WinningPlayerID != "planner" || next.Phase.Turn != 1 || !next.Phase.ResolutionLocked || frontier.SelectedActor != "neutral" || frontier.Current != nil || len(frontier.Queue) != 0 {
		t.Fatalf("terminal source End must not queue neutral Begin or open another year: %+v %+v", next.Terminal, frontier)
	}
}

func TestNativeSourcePlanningYearWaitsForHumansAndCannotSkipTheirBegin(t *testing.T) {
	state := nativeSourcePlanningFixture(t, []string{"planner", "peer"}, true)
	state.Phase.Mode = turns.ModeSimultaneous
	sources := fixtureSources()
	state, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "peer-ready", ActorPlayerID: "peer", Type: CommandRoundComplete}, state.Rules, sources)
	if err != nil || len(events) != 1 || events[0].Type != "command.queued" || state.NativeSourceTurn.Events.SelectedActor != "planner" || !state.AsTurnPolicyState().HasEarlyEnd("peer") {
		t.Fatalf("one unselected human intent should not close planning: %v %v", err, events)
	}
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	oldIDs := sources.IDs.(*sequenceIDs).next
	_, events, _, err = Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "close", ActorPlayerID: "planner", Type: CommandRoundComplete}, state.Rules, sources)
	// The second human has a real Begin, but this small fixture lacks inputs
	// for its full country/body graph. Do not skip that Begin or publish the
	// first human's End independently of the failed original closeout.
	if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || !strings.Contains(err.Error(), "source planning Begin peer") || len(events) != 0 {
		t.Fatalf("missing peer Begin was skipped or the human quorum did not resolve: %v %v", err, events)
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != oldIDs {
		t.Fatal("unjoined peer Begin leaked state or a receipt", err)
	}
}

func TestNativeSourcePlanningReplayCannotOmitPendingAIOutcome(t *testing.T) {
	state := nativeSourcePlanningFixture(t, []string{"planner"}, true)
	sources := fixtureSources()
	state, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "move", ActorPlayerID: "planner", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	cursor := nationForID(&state, "nation-barbarian").NativeParticipant
	cursor.Phase = NativeParticipantPhaseGovernment
	cursor.Pending = &NativeParticipantPending{Phase: cursor.Phase, CommandID: "prior-ai-order", IdempotencyKey: "prior-ai-order", CommandType: CommandSetGovernment, Payload: []byte(`{}`), Turn: 1, Revision: state.Revision, Sequence: state.EventSequence, WorkSequence: 1}
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	oldIDs := sources.IDs.(*sequenceIDs).next
	_, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "close", ActorPlayerID: "planner", Type: CommandRoundComplete}, state.Rules, sources)
	if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || len(events) != 0 {
		t.Fatalf("unconsumed AI outcome unlocked the next year: %v %v", err, events)
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != oldIDs {
		t.Fatal("rejected closeout changed its inputs or allocated a receipt", err)
	}
}

func TestNativeSourcePlanningNeutralDirectorEndQueuesFirstHumanBeginInNextYear(t *testing.T) {
	state := nativeSourcePlanningFixture(t, []string{"planner"}, true)
	state.Phase.Mode = turns.ModeSimultaneous
	sources := fixtureSources()
	state, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "close", ActorPlayerID: "planner", Type: CommandRoundComplete}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	nationForID(&state, "nation-planner").NativeParticipant.Phase = NativeParticipantPhaseMap
	command, cause := positionNativePlanningDirectorSubmission(t, &state, "neutral", &sources)
	next, events, _, err := Apply(state, command, state.Rules, sources)
	if err != nil || len(events) != 1 || events[0].Type != EventNativeActorEnded || events[0].CommandID != command.ID || events[0].ActorPlayerID != "neutral" {
		t.Fatalf("real Director End did not emit its own receipt: %v %v", err, events)
	}
	if next.Phase.Turn != 2 || next.Phase.ResolutionLocked || next.Policy.Stage != turns.StagePlanning || next.Policy.Recalculations != 1 || next.AsTurnPolicyState().ActivePlayer() != "planner" {
		t.Fatalf("neutral End did not reopen next-year planning: %+v %+v", next.Phase, next.Policy)
	}
	frontier := next.NativeSourceTurn.Events
	end := nationForID(&next, "nation-barbarian").NativeEconomy.TurnFlags.LastEnd
	if end == nil || end.FrameTurn != 1 || end.EventSerial <= cause.EventSerial || next.Pollution.Native.SourceEnd.EventActor != "planner" || frontier.SelectedActor != "planner" || frontier.Current != nil || len(frontier.Queue) != 1 {
		t.Fatalf("wrong source End/Begin order or annual callback repeated: end=%+v frontier=%+v", end, frontier)
	}
	begin := frontier.Queue[0]
	if begin.Actor != "planner" || begin.Kind != NativeSourceEventBeginTurn || begin.PlayerRound != 2 || begin.Turn != 2 || begin.Serial <= end.EventSerial {
		t.Fatalf("wrong source Begin after neutral End: %+v", begin)
	}
	if err := beginNativeSourceEvent(&next); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(next, "planner", NativeSourceCallbackPlayerBegin)
	if err != nil || ref.PlayerRound != 2 || ref.ParticipantInvocation != 2 || ref.FrameTurn != 2 {
		t.Fatalf("real Begin did not enter the next invocation: %+v %v", ref, err)
	}
}

func TestNativeSourceHybridPlanningReplayRejectsUnjoinedHandoffAtomically(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(*State)
		leave bool
		want  error
	}{
		{name: "selected actor owes conflict", edit: func(s *State) {
			s.Policy.Wars[0].B = "planner"
		}, want: ErrNativeSourceTurnCallbacksUnavailable},
		{name: "no conflict cannot wrap", edit: func(s *State) {
			s.Policy.Wars = nil
		}, want: ErrNativeSourceTurnCallbacksUnavailable},
		{name: "missing End ecology", edit: func(s *State) {
			nationForID(s, "nation-planner").NativeEconomy.Ecology = nil
		}, want: ErrNativeEconomyUnavailable},
		{name: "queued leave cannot request End", leave: true, want: ErrNativeSourceTurnCallbacksUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := nativeSourcePlanningHandoffFixture(t)
			if tc.edit != nil {
				tc.edit(&state)
			}
			selectedClose := CommandRoundComplete
			if tc.leave {
				selectedClose = CommandLeaveGame
			}
			sources := fixtureSources()
			apply := func(command Command) {
				t.Helper()
				var err error
				state, _, _, err = Apply(state, command, state.Rules, sources)
				if err != nil {
					t.Fatal(err)
				}
			}
			apply(Command{SchemaVersion: CommandSchemaV1, ID: "move", ActorPlayerID: "planner", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)})
			apply(Command{SchemaVersion: CommandSchemaV1, ID: "planner-early-end", ActorPlayerID: "planner", Type: selectedClose})
			apply(Command{SchemaVersion: CommandSchemaV1, ID: "other-early-end", ActorPlayerID: "conflict-first", Type: CommandRoundComplete})
			before, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			oldIDs := sources.IDs.(*sequenceIDs).next
			_, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "resolve", ActorPlayerID: "conflict-peer", Type: CommandRoundComplete}, state.Rules, sources)
			if !errors.Is(err, tc.want) || len(events) != 0 {
				t.Fatalf("unjoined closeout produced a receipt or wrong error: %v %v", err, events)
			}
			after, err := CanonicalStateJSON(state)
			if err != nil || !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != oldIDs {
				t.Fatal("failed End trial leaked a queued body, RNG, event identity or policy mutation", err)
			}
		})
	}
}

func TestNativeSourceHybridConflictPassEndsSelectedHumanAndQueuesNextBegin(t *testing.T) {
	sources := fixtureSources()
	state := enterNativeSourceHybridConflictFixture(t, nativeSourcePlanningHandoffFixture(t), sources)
	before := state.NativeSourceTurn.Events.Consumed
	next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "conflict-pass", ActorPlayerID: "conflict-first", Type: CommandPass}, state.Rules, sources)
	if err != nil || len(events) != 1 || events[0].Type != EventNativeActorEnded || events[0].ActorPlayerID != "conflict-first" || events[0].CommandID != "conflict-pass" {
		t.Fatalf("ordinary conflict PASS did not publish its own receipt: %v %v", err, events)
	}
	if next.Policy.Stage != turns.StageConflict || next.Policy.ComponentIndex != state.Policy.ComponentIndex || next.Phase.Turn != state.Phase.Turn || next.Phase.ResolutionLocked || next.AsTurnPolicyState().ActivePlayer() != "conflict-peer" {
		t.Fatal("ordinary conflict PASS changed phase/year instead of advancing the active conflict actor")
	}
	ended := nationForID(&next, "nation-conflict-first").NativeEconomy
	if flags := ended.TurnFlags; !flags.IsTurnOver || flags.LastEnd == nil || flags.LastEnd.Actor != "conflict-first" || flags.LastEnd.EventKind != NativeSourceEventEndTurn || flags.LastEnd.FrameTurn != state.Phase.Turn || !ended.Ecology.Ended {
		t.Fatalf("ordinary conflict PASS did not run the selected human's End: %+v", flags)
	}
	frontier := next.NativeSourceTurn.Events
	if frontier.SelectedActor != "conflict-peer" || frontier.Current != nil || frontier.Consumed != before+1 || len(frontier.Queue) != 1 {
		t.Fatalf("source End did not retain the next Begin: %+v", frontier)
	}
	begin := frontier.Queue[0]
	if begin.Kind != NativeSourceEventBeginTurn || begin.Actor != "conflict-peer" || begin.Turn != state.Phase.Turn || begin.PlayerRound != 1 || *nationForID(&next, "nation-conflict-peer").NativeParticipant.SourceRound != 0 {
		t.Fatalf("the next Begin did not retain its genuine old-round+1 arguments: %+v", begin)
	}

	positionNativeSourcePlanningAfterBegin(t, &next, "conflict-peer")
	assertNativeSourceConflictPassUnavailable(t, next, "conflict-peer", sources)
}

func TestNativeSourceHybridConflictPassCannotSkipAnInterveningSourceSlot(t *testing.T) {
	sources := fixtureSources()
	// The phase's next component member is conflict-peer, but the real source
	// next slot is conflict-bystander, who has no conflict subturn.
	state := enterNativeSourceHybridConflictFixture(t, nativeSourcePlanningHandoffFixture(t, "conflict-bystander"), sources)
	assertNativeSourceConflictPassUnavailable(t, state, "conflict-first", sources)
}

func TestNativeSourceHybridConflictPassEntersNextComponentAtNextSourceSlot(t *testing.T) {
	for _, neutral := range []bool{false, true} {
		t.Run(fmt.Sprintf("neutral=%t", neutral), func(t *testing.T) {
			sources := fixtureSources()
			state := enterNativeSourceHybridConflictFixture(t, nativeSourceTwoConflictsFixture(t, neutral), sources)
			state = passNativeSourceCrossComponentFixture(t, state, "conflict-first", sources)
			positionNativeSourcePlanningAfterBegin(t, &state, "conflict-peer")
			state = reloadNativeSourceConflictFixture(t, state)
			consumed := state.NativeSourceTurn.Events.Consumed
			next := passNativeSourceCrossComponentFixture(t, state, "conflict-peer", sources)
			if next.Policy.Stage != turns.StageConflict || next.Policy.ComponentIndex != 1 || next.Phase.Turn != state.Phase.Turn || next.Phase.ResolutionLocked || next.Policy.Recalculations != state.Policy.Recalculations || next.AsTurnPolicyState().ActivePlayer() != "next-first" {
				t.Fatal("the accepted PASS did not advance exactly one conflict component in the current year")
			}
			end := nationForID(&next, "nation-conflict-peer").NativeEconomy
			if flags := end.TurnFlags; !end.Ecology.Ended || !flags.IsTurnOver || flags.LastEnd == nil || flags.LastEnd.Actor != "conflict-peer" || flags.LastEnd.FrameTurn != state.Phase.Turn || flags.LastEnd.EventKind != NativeSourceEventEndTurn {
				t.Fatalf("source Player.EndTurn did not run for the outgoing actor: %+v", flags)
			}
			if neutral && (*nationForID(&next, "nation-barbarian").NativeParticipant.SourceRound != 0 || next.Pollution.Native.SourceEnd != nil || next.Phase.ActivePlayerOrder[len(next.Phase.ActivePlayerOrder)-1] != "neutral") {
				t.Fatal("same-year PASS ran the annual callback or retired the live neutral slot")
			}
			next = reloadNativeSourceConflictFixture(t, next)
			frontier := next.NativeSourceTurn.Events
			if frontier.Current != nil || frontier.Consumed != consumed+1 || frontier.SelectedActor != "next-first" || len(frontier.Queue) != 1 {
				t.Fatalf("PASS did not publish the genuine source handoff: %+v", frontier)
			}
			begin := frontier.Queue[0]
			if begin.Kind != NativeSourceEventBeginTurn || begin.Actor != "next-first" || begin.PlayerRound != 1 || begin.Turn != state.Phase.Turn || begin.Serial <= end.TurnFlags.LastEnd.EventSerial || *nationForID(&next, "nation-next-first").NativeParticipant.SourceRound != 0 {
				t.Fatalf("next Begin was skipped, run early, or lost: %+v", begin)
			}
			if err := beginNativeSourceEvent(&next); err != nil {
				t.Fatal(err)
			}
			ref, err := CurrentNativeSourceCallbackReference(next, "next-first", NativeSourceCallbackPlayerBegin)
			if err != nil || ref.EventSerial != begin.Serial || ref.PlayerRound != 1 || ref.FrameTurn != state.Phase.Turn {
				t.Fatalf("next component's Begin could not resume: %+v (%v)", ref, err)
			}
		})
	}
}

func TestNativeSourceHybridConflictPassCannotEnterNextComponentAcrossUnfinishedWork(t *testing.T) {
	for _, test := range []struct {
		name    string
		between []string
		edit    func(*State)
	}{
		{name: "intervening live slot", between: []string{"bystander"}},
		{name: "queued AI outcome", edit: func(s *State) {
			cursor := nationForID(s, "nation-barbarian").NativeParticipant
			cursor.Phase = NativeParticipantPhaseGovernment
			cursor.Pending = &NativeParticipantPending{Phase: cursor.Phase, CommandID: "prior-ai-order", IdempotencyKey: "prior-ai-order", CommandType: CommandSetGovernment, Payload: []byte(`{}`), Turn: 1, Revision: s.Revision, Sequence: s.EventSequence, WorkSequence: 1}
		}},
		{name: "retained order", edit: func(s *State) {
			policy := s.AsTurnPolicyState()
			policy.Queue = []turns.Command{policyEnvelope(Command{SchemaVersion: CommandSchemaV1, ID: "retained", ActorPlayerID: "planner", Type: CommandNoop}, s.EventSequence)}
			*s = s.WithTurnPolicyState(policy)
		}},
		{name: "earlier component member has no End", edit: func(s *State) {
			flags := nationForID(s, "nation-conflict-first").NativeEconomy.TurnFlags
			flags.LastEnd, flags.IsTurnOver = nil, false
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			sources := fixtureSources()
			state := enterNativeSourceHybridConflictFixture(t, nativeSourceTwoConflictsFixture(t, true, test.between...), sources)
			state = passNativeSourceCrossComponentFixture(t, state, "conflict-first", sources)
			positionNativeSourcePlanningAfterBegin(t, &state, "conflict-peer")
			if test.edit != nil {
				test.edit(&state)
			}
			assertNativeSourceConflictPassUnavailable(t, state, "conflict-peer", sources)
		})
	}
}

func nativeSourceTwoConflictsFixture(t *testing.T, neutral bool, between ...string) State {
	t.Helper()
	actors := append([]string{"planner", "conflict-first", "conflict-peer"}, between...)
	actors = append(actors, "next-first", "next-peer")
	state := nativeSourcePlanningFixture(t, actors, neutral)
	state.Policy.Wars = []TurnPolicyWar{{A: "conflict-first", B: "conflict-peer"}, {A: "next-first", B: "next-peer"}}
	return state
}

func passNativeSourceCrossComponentFixture(t *testing.T, state State, actor string, sources Sources) State {
	t.Helper()
	command := Command{SchemaVersion: CommandSchemaV1, ID: actor + "-pass", ActorPlayerID: actor, Type: CommandPass}
	next, events, _, err := Apply(state, command, state.Rules, sources)
	if err != nil || len(events) != 1 || events[0].Type != EventNativeActorEnded || events[0].ActorPlayerID != actor || events[0].CommandID != command.ID || events[0].Sequence != state.EventSequence+1 {
		t.Fatalf("%s did not publish exactly its original PASS receipt: %v %v", actor, err, events)
	}
	return next
}

func reloadNativeSourceConflictFixture(t *testing.T, state State) State {
	t.Helper()
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	next, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func assertNativeSourceConflictPassUnavailable(t *testing.T, state State, actor string, sources Sources) {
	t.Helper()
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	oldIDs := sources.IDs.(*sequenceIDs).next
	_, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "unjoined-pass", ActorPlayerID: actor, Type: CommandPass}, state.Rules, sources)
	if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || len(events) != 0 {
		t.Fatalf("unjoined conflict PASS produced a receipt or wrong error: %v %v", err, events)
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != oldIDs {
		t.Fatal("unjoined conflict PASS mutated the old frontier", err)
	}
}

func enterNativeSourceHybridConflictFixture(t *testing.T, state State, sources Sources) State {
	t.Helper()
	for _, actor := range state.Phase.ActivePlayerOrder {
		if state.Barbarians != nil && actor == state.Barbarians.PlayerID {
			continue // The real slot 0 never submits a human close intent.
		}
		var err error
		state, _, _, err = Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: actor + "-ready", ActorPlayerID: actor, Type: CommandRoundComplete}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
	}
	if state.Policy.Stage != turns.StageConflict || state.AsTurnPolicyState().ActivePlayer() != "conflict-first" || state.NativeSourceTurn.Events.SelectedActor != "conflict-first" {
		t.Fatal("fixture did not enter hybrid conflict via the planning replay handoff")
	}
	positionNativeSourcePlanningAfterBegin(t, &state, "conflict-first")
	return state
}

func TestNativeSourceSequentialAndLongTurnPassStillQueueNextBegin(t *testing.T) {
	for _, mode := range []string{turns.ModeSequential, turns.ModeLongTurn} {
		t.Run(mode, func(t *testing.T) {
			state := nativeSourcePlanningHandoffFixture(t)
			state.Phase.Mode = mode
			next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "pass", ActorPlayerID: "planner", Type: CommandPass}, state.Rules, fixtureSources())
			if err != nil || len(events) != 1 || events[0].Type != EventNativeActorEnded {
				t.Fatalf("ordinary PASS changed: %v %v", err, events)
			}
			f := next.NativeSourceTurn.Events
			if next.Phase.Turn != state.Phase.Turn || f.Consumed != state.NativeSourceTurn.Events.Consumed+1 || f.SelectedActor != "conflict-first" || len(f.Queue) != 1 || f.Queue[0].Kind != NativeSourceEventBeginTurn || f.Queue[0].Actor != f.SelectedActor {
				t.Fatalf("ordinary PASS lost its source handoff: %+v", f)
			}
		})
	}
}

// Component setup positions the first caller after its Begin prefix; this test
// concerns End and the pending Begin handoff, not the full country/Begin graph.
func nativeSourcePlanningHandoffFixture(t *testing.T, betweenConflictActors ...string) State {
	t.Helper()
	actors := append([]string{"planner", "conflict-first"}, betweenConflictActors...)
	actors = append(actors, "conflict-peer")
	state := nativeSourcePlanningFixture(t, actors, false)
	state.Policy.Wars = []TurnPolicyWar{{A: "conflict-first", B: "conflict-peer"}}
	return state
}

func nativeSourcePlanningFixture(t *testing.T, actors []string, neutral bool, configure ...func(*rules.RuntimeRules)) State {
	t.Helper()
	ctx := context.Background()
	state := nativeParticipantLifecycleFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativePhysicalQueueVersion = rules.NativePhysicalQueueVersion
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	runtime.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	runtime.NativeUnitHealthVersion = rules.NativeUnitHealthVersion
	runtime.PollutionDisabled = true
	if neutral {
		_, annual := barbarianFixture(t)
		runtime.Risk = annual.Risk
		runtime.Risk.FirstTurn = 1
		startYear := 2100
		runtime.Calendar = rules.RuntimeCalendar{StartYear: &startYear, EpochTurn: 1, Periods: []rules.RuntimeCalendarPeriod{{YearsPerTurn: 1}}}
	}
	runtime.NativeEconomy.GoldStatsVersion = rules.NativeGoldStatsVersion
	runtime.NativeEconomy.PipelineVersion = rules.NativeEconomicPipelineV1
	for _, g := range runtime.NativeEconomy.Governments {
		runtime.NativeEconomy.PipelineGovernments = append(runtime.NativeEconomy.PipelineGovernments, rules.NativeEconomicPipelineGovernment{ID: g.ID, PollutionCoefficient: 1})
	}
	runtime.NativeEconomy.PipelineConstants = &rules.NativeEconomicPipelineConstants{AveragePollutionTurns: 5}
	runtime.NativeEconomy.WorldEcology = &rules.NativeWorldEcology{
		Version: rules.NativeWorldEcologyVersion, Meridians: make([]float64, 6), Ozone: make([]rules.NativeWorldOzoneBand, 7),
		Warming: []rules.NativeWarmingTransition{{From: "TERRAIN_PLAINS", To: "TERRAIN_WATER_SHALLOW"}}, RiverLength: 1, RiverCellWidth: 1, RiverCellHeight: 1,
	}
	runtime.Movement.Terrains = []rules.RuntimeTerrain{{ID: "TERRAIN_PLAINS", Cost: 1, Domains: []string{"land"}}, {ID: "TERRAIN_WATER_SHALLOW", Cost: 1, Domains: []string{"sea"}}}
	unitSource := ""
	for _, unit := range runtime.Units {
		unitSource += fmt.Sprintf("%s { MaxHP 10 }\n", unit.ID)
	}
	hp, err := rules.CompileNativeUnitHealth([]byte(unitSource))
	if err != nil {
		t.Fatal(err)
	}
	for i := range runtime.Units {
		runtime.Units[i].NativeHealth, runtime.Units[i].SourceIndex = &hp[i], i+1
	}
	runtime.CombatModifierAbsence, err = rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) { return []byte("// No EndTurn hooks\n"), nil })
	if err != nil {
		t.Fatal(err)
	}
	if neutral {
		runtime.NativeTurnConstants, err = rules.CompileNativeTurnConstants([]byte("CITY_HEAL_RATE 1 NORMAL_HEAL_RATE 1 END_OF_GAME_YEAR_EARLY_WARNING 2200 END_OF_GAME_YEAR 2300"))
		if err != nil {
			t.Fatal(err)
		}
	}
	runtime.NativeWorldUnion, err = rules.CompileNativeWorldUnion([]byte(`ENDGAME_PROCESSING_TOWER { TerrainImprovement TILEIMP_TEST }
ENDGAME_GAIA_COMPUTER {}
ENDGAME_POWER_SATELLITE {}`))
	if err != nil {
		t.Fatal(err)
	}
	runtime.TerrainImprovements = append(runtime.TerrainImprovements, rules.RuntimeTerrainImprovementDefinition{ID: "TILEIMP_TEST"})
	for _, configureRuntime := range configure {
		configureRuntime(runtime)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	runtime = mustNativeBirthRuntime(t, state)
	state.Phase.Mode = turns.ModeHybrid
	state.Tiles = []Tile{{ID: "t0", X: 0, Terrain: "TERRAIN_PLAINS", Open: true}, {ID: "t1", X: 1, Terrain: "TERRAIN_PLAINS", Open: true}}
	if neutral {
		state.Barbarians = &BarbarianState{PlayerID: "neutral"}
		state, err = ConstructNativeParticipant(ctx, state, NativeParticipantSetup{PlayerID: "neutral", NationID: "nation-barbarian", CivilizationID: "BARBARIAN", NativeIndex: 0, Controller: ControllerAI, Gender: rules.NativeGenderMale})
		if err != nil {
			t.Fatal(err)
		}
		state.Pollution = &PollutionState{History: make([]int64, 5), Native: &NativeWorldEcologyCache{Version: NativeWorldEcologyCacheVersion, RulesHash: hash, CreatedTurn: 1, BeginTurn: 1, BeginActors: []string{}}}
	}
	for i, actor := range actors {
		state, err = ConstructNativeParticipant(ctx, state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: i + 1, Controller: ControllerHuman})
		if err != nil {
			t.Fatal(err)
		}
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	for _, init := range []func(*State) error{
		func(s *State) error { return InitializeNativeDiplomaticGenesis(s, program) },
		InitializeNativePhysicalOrder, InitializeNativeSourceTurn, InitializeNativeSourceEvents,
	} {
		if err = init(&state); err != nil {
			t.Fatal(err)
		}
	}
	positionNativeSourcePlanningAfterBegin(t, &state, "planner")
	mover := Unit{ID: "mover", OwnerID: "planner", TileID: "t0"}
	if err = applyUnitDefinition(&mover, runtime.Units[0]); err != nil {
		t.Fatal(err)
	}
	mover.Movement = mover.MaxMovement
	state.Units = []Unit{mover}
	if err = NativePhysicalUnitAppended(&state, "mover"); err != nil {
		t.Fatal(err)
	}
	if err = InitializeNativeLifecycleJournal(&state, "planner"); err != nil {
		t.Fatal(err)
	}
	return state
}

// Position the component fixture after its real queued Begin entry. These tests
// cover End dispatch, not the other callbacks needed to execute a full Begin.
func positionNativeSourcePlanningAfterBegin(t *testing.T, state *State, actor string) {
	t.Helper()
	runtime := mustNativeBirthRuntime(t, *state)
	if err := beginNativeSourceEvent(state); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	if err := beginNativePlayerTurnFlags(state, ref); err != nil {
		t.Fatal(err)
	}
	session := &nativeSourceResolutionSession{ctx: context.Background(), state: state, runtime: runtime, actor: actor, processing: true}
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventPollutionTurn, Actor: actor}); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(state); err != nil {
		t.Fatal(err)
	}
	if err := session.runPollutionTurnEvent(callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
}

func positionNativePlanningDirectorSubmission(t *testing.T, state *State, actor string, sources *Sources) (Command, NativeSourceCallbackReference) {
	t.Helper()
	positionNativeSourcePlanningAfterBegin(t, state, actor)
	// Position a component fixture at the last matching callback; matching and
	// AI policy are not under test. Use the real Director request/dispatch and
	// run the ordinary engine admission and End chain from that frontier.
	ctx := context.Background()
	runtime := mustNativeBirthRuntime(t, *state)
	cycles, err := nativeSourceMatchingCycles(runtime)
	if err != nil {
		t.Fatal(err)
	}
	h := state.NativeSourceTurn
	cursor := nationForID(state, nationForPlayer(*state, actor)).NativeParticipant
	cursor.Phase = NativeParticipantPhaseMap
	h.Generation++
	h.Stage = NativeSourceStageCallback
	h.Events.Current = &NativeSourceEvent{Serial: h.Events.NextSerial, Kind: NativeSourceEventProcessMatches, Actor: actor, Turn: state.Phase.Turn, PlayerRound: 1, MatchCycle: cycles - 1, Callback: NativeSourceCallbackMatchResources, CallbackOrdinal: 1, CallbackFrameGeneration: h.Generation}
	h.Events.NextSerial++
	cause, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackMatchResources)
	if err != nil {
		t.Fatal(err)
	}
	session := nativeSourceResolutionSession{ctx: ctx, state: state, actor: actor, runtime: runtime, processing: true, purpose: nativeParticipantExecute}
	if err := session.requestSourceDirectorEnd(cause); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	work, err := NewAIPlayerWork(actor, state.Phase.Turn, 1, []byte(`{"schema":"ctp2-2003-ai-controller-v1"}`))
	if err != nil {
		t.Fatal(err)
	}
	command := Command{SchemaVersion: CommandSchemaV1, ID: "director-end", IdempotencyKey: "director-end", ActorPlayerID: actor, Type: CommandPass, Payload: []byte(`{}`), AI: &AIWorkTransition{Next: work}}
	sources.PrepareNativeParticipantProgress = func(_ State, r NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		return NewNativeParticipantPolicyAdmission(r, NativeParticipantPolicyProposeBody, &NativeParticipantPolicyBody{Type: CommandPass, Payload: command.Payload, CommandID: command.ID, Work: command.AI})
	}
	return command, cause
}
