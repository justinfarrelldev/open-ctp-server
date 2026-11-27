package engine

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func fifoEntryDelta(s State, h *NativeSourceTurnState) bool {
	mask, ok := fifoEntryWriterDelta(s, h)
	return ok && mask == 0
}

func TestPrivateFIFOEntryDelta(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	before := *s.state
	if err := s.beginJustFinishedPrivateEvent(); err != nil {
		t.Fatal(err)
	}
	h := s.state.NativeSourceTurn
	if !fifoEntryDelta(before, h) {
		t.Fatal("actual admitted FIFO entry rejected")
	}
	for _, edit := range []func(*NativeSourceTurnState){
		func(n *NativeSourceTurnState) { n.Events.NextSerial++ },
		func(n *NativeSourceTurnState) { n.Events.Current.Serial++ },
		func(n *NativeSourceTurnState) { n.Actor = "other" },
		func(n *NativeSourceTurnState) { n.Generation++ },
		func(n *NativeSourceTurnState) { n.Events.Consumed++ },
		func(n *NativeSourceTurnState) { n.Scheduler.Slots[31].Work = nil },
	} {
		n := cloneNativeSourceTurn(h)
		edit(n)
		if fifoEntryDelta(before, n) {
			t.Fatal("accepted unexpected header write")
		}
	}
}

func TestPhaseTailCandidateDelta(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	before := *s.state
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	h := s.state.NativeSourceTurn
	if !phaseTailDelta(before, h) {
		t.Fatal("actual inserted and consumed phase tail rejected")
	}
	for _, edit := range []func(*NativeSourceTurnState){
		func(n *NativeSourceTurnState) { n.Events.NextSerial++ },
		func(n *NativeSourceTurnState) { n.Events.Queue[0].Kind = NativeSourceEventCreatedArmy },
		func(n *NativeSourceTurnState) { n.Events.Queue[0].PlayerRound++ },
		func(n *NativeSourceTurnState) { n.Scheduler.Slots[31].Work = nil },
	} {
		n := cloneNativeSourceTurn(h)
		edit(n)
		if phaseTailDelta(before, n) {
			t.Fatal("accepted changed phase tail")
		}
	}
}

// The mutation is in the detached writer, not its admitted input. A failed
// candidate must report the same first error without publishing the header.
func TestFIFOEntryCandidateMutationMatchesFull(t *testing.T) {
	for name, mutate := range map[string]func(*NativeSourceTurnState){
		"last-slot": func(h *NativeSourceTurnState) { h.Scheduler.Slots[31].Work.PrunedCounts["corrupt"] = 1 },
		"fifo":      func(h *NativeSourceTurnState) { h.Events.NextSerial++ },
		"slot-before-fifo": func(h *NativeSourceTurnState) {
			h.Events.NextSerial++
			h.Scheduler.Slots[31].Work.PrunedCounts["corrupt"] = 1
		},
		"header-before-slot": func(h *NativeSourceTurnState) {
			h.Version = "unknown"
			h.Scheduler.Slots[31].Work.PrunedCounts["corrupt"] = 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
			if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
				t.Fatal(err)
			}
			old := s.state.NativeSourceTurn
			clone := func(h *NativeSourceTurnState) *NativeSourceTurnState {
				n := cloneNativeSourceTurn(h)
				mutate(n)
				return n
			}
			want := beginSourceEventWithClone(s.state, clone, s)
			got := s.beginAdmittedFIFOEvent(clone)
			if want == nil || got == nil || want.Error() != got.Error() || s.state.NativeSourceTurn != old {
				t.Fatalf("want %v, got %v, published=%v", want, got, s.state.NativeSourceTurn != old)
			}
		})
	}
}

// Fault injection inside each exact-current slot form: these rows cannot
// inherit the preceding generation's result. Use the original validator as
// the diagnostic oracle, including ordering before the FIFO validator.
func TestFIFOOnlyCandidateReplaysSensitiveSlot(t *testing.T) {
	for _, p := range []*NativeSourceMatchingPass{{Batch: &NativeSourceMoveBatch{}}, {RuinFollowup: &NativeSourceRuinFollowup{}}, {Paired: &NativeSourcePairedMatch{}}} {
		s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
		h := s.state.NativeSourceTurn
		h.Scheduler.Slots[31].Work.Matching = p
		h.Events.NextSerial++
		want := validateNativeSourceTurn(*s.state, s.runtime)
		got := validateFIFOOnlyCandidate(*s.state, s.runtime)
		if want == nil || got == nil || got.Error() != want.Error() {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestFIFOEntryPreservesWaitingSortButExcludesSensitiveHeads(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	before := *s.state
	if err := s.beginJustFinishedPrivateEvent(); err != nil {
		t.Fatal(err)
	}
	head := &before.NativeSourceTurn.Events.Queue[0]
	current := s.state.NativeSourceTurn.Events.Current
	head.Kind, current.Kind, current.Callback = NativeSourceEventProcessMatches, NativeSourceEventProcessMatches, NativeSourceCallbackProcessSquadChanges
	ref := NativeSourceCallbackReference{Actor: head.Actor, PlayerRound: head.PlayerRound, FrameTurn: head.Turn, EventSerial: head.Serial - 1}
	a, e1 := nativeSourceHumanSortWaitingPass(before, ref)
	b, e2 := nativeSourceHumanSortWaitingPass(*s.state, ref)
	if a != head.Serial || b != a || e1 != nil || e2 != nil || !fifoEntryDelta(before, s.state.NativeSourceTurn) {
		t.Fatalf("lost waiting pass: %d/%v vs %d/%v", a, e1, b, e2)
	}
	for _, pair := range []struct {
		kind     NativeSourceEventKind
		callback NativeSourceCallbackKind
	}{
		{NativeSourceEventBeginTurn, NativeSourceCallbackPlayerBegin},
		{NativeSourceEventCreateUnit, NativeSourceCallbackCreateUnit},
		{NativeSourceEventCreatedArmy, NativeSourceCallbackCreatedArmy},
		{NativeSourceEventBuyFront, NativeSourceCallbackBuyFront},
		{NativeSourceEventProposalShown, NativeSourceCallbackKind(NativeSourceEventProposalShown)},
	} {
		head.Kind, current.Kind, current.Callback = pair.kind, pair.kind, pair.callback
		if fifoEntryDelta(before, s.state.NativeSourceTurn) {
			t.Fatalf("unexpected reuse for %s", pair.kind)
		}
	}
}

// Compare two entry candidates after admission of the *same* dispatch image.
// Unlike a comparison with a borrowed context, neither arm pays to validate
// the input again. This detects restoring the candidate sweep by mistake.
func TestAdmittedFIFOEntryWork(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	pinned, err := readOnlyRuntimeForState(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	s.runtime = pinned
	run := func(full bool) (State, float64) {
		var result State
		n := testing.AllocsPerRun(4, func() {
			state := *s.state
			trial := *s
			trial.state = &state
			var err error
			if full {
				err = beginValidatedNativeSourceEvent(&state, pinned, clonePrivateEventFrontier, nil, &trial)
			} else {
				err = trial.beginJustFinishedPrivateEvent()
			}
			if err != nil {
				t.Fatal(err)
			}
			result = state
		})
		return result, n
	}
	a, full := run(true)
	b, partial := run(false)
	if !reflect.DeepEqual(a, b) || partial >= full {
		t.Fatalf("FIFO candidate parity/work: %.0f allocations incremental vs %.0f full", partial, full)
	}
	t.Logf("FIFO candidate allocations: %.0f incremental vs %.0f full", partial, full)
}

func TestFIFOEntryWriterTracksChangedWork(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	old := *s.state
	if err := s.beginJustFinishedPrivateEvent(); err != nil {
		t.Fatal(err)
	}
	h := cloneNativeSourceTurn(s.state.NativeSourceTurn)
	h.Scheduler.Slots[3].Work = nil
	h.Scheduler.Slots[31].Work.PrunedCounts["corrupt"] = 1
	if mask, ok := fifoEntryWriterDelta(old, h); !ok || mask != 1<<3|1<<31 {
		t.Fatalf("got %032b %v", mask, ok)
	}
	h.Scheduler.Slots[8].Goals = nil
	if _, ok := fifoEntryWriterDelta(old, h); ok {
		t.Fatal("goal image outside work-only delta")
	}
}

func TestFIFOEntryChangedWorkChecksBirthsBeforeSlotDiagnostics(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	old := *s.state
	if err := s.beginJustFinishedPrivateEvent(); err != nil {
		t.Fatal(err)
	}
	candidate := *s.state
	h := cloneNativeSourceTurn(candidate.NativeSourceTurn)
	candidate.NativeSourceTurn = h
	h.Scheduler.Slots[1].Work.Squads = nil
	h.Scheduler.Slots[31].Work.SquadBirths = []NativeSourceSquadBirth{{ArmyID: "orphan"}}
	want := validateNativeSourceTurn(candidate, s.runtime)
	prior := old.NativeSourceTurn
	got := publishAdmittedFIFOEntry(&old, h, s.runtime)
	if want == nil || want.Error() != "current work lost initial constructor coverage" || got == nil || got.Error() != want.Error() || old.NativeSourceTurn != prior {
		t.Fatalf("cold %v writer %v", want, got)
	}
}
