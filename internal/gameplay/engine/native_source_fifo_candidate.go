package engine

import (
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type fifoHeaderPublisher func(*State, *NativeSourceTurnState, *rules.RuntimeRules) error

// Only the uninterrupted admitted entry calls this publisher. It cannot
// publish replacement bodies, participants, sight or rules. BeginTurn, whose
// writer also changes the participant cursor, has a separate full admission.
func publishAdmittedFIFOEntry(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
	changed, closed := fifoEntryWriterDelta(*world, h)
	return publishFIFOHeader(world, h, r, changed, closed)
}

func publishFIFOHeader(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules, changed uint32, closedDelta bool) error {
	next := *world
	next.NativeSourceTurn = h
	if !closedDelta || !schedulerFIFOWithoutProposals(*world) {
		if err := validateNativeSourceTurn(next, r); err != nil {
			return err
		}
	} else if err := validateSchedulerWriterCandidate(next, r, changed, generationDependentSlots(world.NativeSourceTurn)); err != nil {
		return err
	}
	world.NativeSourceTurn = h
	return nil
}

// Compare complete writer images (including nil/empty normalization). The
// actor and selected participant stay fixed. Admission of the new callback,
// subject and queue is still performed by validateNativeSourceEvents.
func fifoEntryWriterDelta(s State, h *NativeSourceTurnState) (uint32, bool) {
	if !fifoEntryHeaderDelta(s, h) {
		return 0, false
	}
	return changedFIFOWork(s.NativeSourceTurn.Scheduler, h.Scheduler, func(a, b *NativeSourceSchedulerWork) bool { return reflect.DeepEqual(a, b) })
}

func fifoEntryHeaderDelta(s State, h *NativeSourceTurnState) bool {
	old := s.NativeSourceTurn
	if old == nil || h == nil || old.Generation <= 1 || old.Generation == ^uint64(0) || old.Stage != NativeSourceStageDispatch || old.Events == nil || h.Events == nil || old.Events.Current != nil || h.Events.Current == nil || len(old.Events.Queue) == 0 {
		return false
	}
	want := *old
	want.Generation++
	want.Stage = NativeSourceStageCallback
	want.EnteredRevision, want.EnteredSequence = s.Revision, s.EventSequence
	q := *old.Events
	e := q.Queue[0]
	if e.Actor != old.Actor || old.Actor != q.SelectedActor {
		return false
	}
	// Closed read-only entry handlers. In particular neither end gains/loses
	// a PlayerBegin cursor exception, CreateUnit/CreatedArmy witness, proposal,
	// or ProcessMatches waiting-Sort serial (that join considers Queue + Current).
	switch e.Kind {
	case NativeSourceEventProcessMatches,
		NativeSourceEventFinishBegin,
		NativeSourceEventFinishBuildPhase,
		NativeSourceEventStartMovePhase,
		NativeSourceEventAIFinishBegin,
		NativeSourceEventBeginScheduler,
		NativeSourceEventBeginGovernment,
		NativeSourceEventAttemptRevolt,
		NativeSourceEventBeginEndGame,
		NativeSourceEventBeginAgreements,
		NativeSourceEventBeginImprovements,
		NativeSourceEventBeginSupport,
		NativeSourceEventBeginArmy,
		NativeSourceEventBeginUnit,
		NativeSourceEventUnitVision,
		NativeSourceEventCityVision,
		NativeSourceEventBeginAllCities,
		NativeSourceEventCityBegin,
		NativeSourceEventBeginProduction,
		NativeSourceEventBuildFront,
		NativeSourceEventCityPreProduction,
		NativeSourceEventNextStrategicState,
		NativeSourceEventNextDiplomaticState,
		NativeSourceEventComputeMotivations,
		NativeSourceEventStartNegotiations,
		NativeSourceEventPeaceMovement,
		NativeSourceEventPollutionTurn,
		NativeSourceEventWormholeTurn,
		NativeSourceEventPlayerPatience,
		NativeSourceEventResetMovement:
	default:
		return false
	}
	ordinal, known := nativeSourceCallbackOrdinal(e.Kind, h.Events.Current.Callback)
	if !known || ordinal != 0 {
		return false
	}
	e.Callback = h.Events.Current.Callback
	e.CallbackFrameGeneration = want.Generation
	q.Queue = q.Queue[1:]
	q.Current = &e
	want.Events = &q
	want.Scheduler = h.Scheduler
	return reflect.DeepEqual(&want, h)
}

// FIFO entry can detach and normalize Work. Everything outside Work,
// including the cross-slot origin and birth sets, must match the admission.
func changedFIFOWork(before, after *NativeSourceSchedulerState, sameWork func(*NativeSourceSchedulerWork, *NativeSourceSchedulerWork) bool) (uint32, bool) {
	if before == after {
		return 0, true
	}
	if before == nil || after == nil || len(before.Slots) != rules.OriginalMaxPlayers || len(after.Slots) != len(before.Slots) {
		return 0, false
	}
	a, b := *before, *after
	a.Slots, b.Slots = nil, nil
	if !reflect.DeepEqual(a, b) {
		return 0, false
	}
	var changed uint32
	for i, x := range before.Slots {
		y := after.Slots[i]
		if !sameWork(x.Work, y.Work) {
			changed |= 1 << i
		}
		x.Work, y.Work = nil, nil
		if !reflect.DeepEqual(x, y) {
			return 0, false
		}
	}
	return changed, true
}

// The scheduler header, observer data, initial birth archives, goal ownership
// and all historical upper bounds were admitted. Exact-generation/pending
// matching proofs are not monotone. Replay their slots in diagnostic order.
func validateFIFOOnlyCandidate(next State, r *rules.RuntimeRules) error {
	if err := validateNativeSourceTurnBeforeScheduler(next, r); err != nil {
		return err
	}
	if err := validateParticipantAndFIFOSlots(next, r, -1); err != nil {
		return err
	}
	return validateNativeSourceTurnAfterScheduler(next, r)
}

func validateParticipantAndFIFOSlots(next State, r *rules.RuntimeRules, participantSlot int) error {
	var slots uint32
	for index, slot := range next.NativeSourceTurn.Scheduler.Slots {
		if index == participantSlot || schedulerMatchingNeedsFIFO(slot.Work) && !(participantSlot >= 0 && beginIndependentMoveBatch(slot.Work.Matching)) {
			slots |= 1 << index
		}
	}
	return validateSchedulerWriterSlots(next, r, slots)
}

// PlayerEvent.cpp's three headless phase tails have one mandatory AddEvent
// at TAIL and no intervening world effect. Compare against the admitted
// pre-insertion writer: validating the insertion's FIFO alone was not a new
// scheduler admission. The caller checks the scheduler images separately.
func phaseTailHeaderDelta(admitted State, h *NativeSourceTurnState) bool {
	old := admitted.NativeSourceTurn
	if old == nil || h == nil || old.Stage != NativeSourceStageCallback || old.Generation <= 1 || old.Generation == ^uint64(0) || old.Events == nil || old.Events.Current == nil {
		return false
	}
	q := *old.Events
	c := q.Current
	if old.Actor != q.SelectedActor || c.Actor != old.Actor || q.NextSerial == ^uint64(0) || q.Consumed == ^uint64(0) {
		return false
	}
	var kind NativeSourceEventKind
	switch c.Kind {
	case NativeSourceEventFinishBegin:
		kind = NativeSourceEventFinishBuildPhase
	case NativeSourceEventFinishBuildPhase:
		kind = NativeSourceEventStartMovePhase
	case NativeSourceEventStartMovePhase:
		kind = NativeSourceEventAIFinishBegin
	default:
		return false
	}
	q.Queue = append(slices.Clip(q.Queue), NativeSourceEvent{Kind: kind, Actor: c.Actor, Turn: c.Turn, PlayerRound: c.PlayerRound, Serial: q.NextSerial})
	q.Current = nil
	q.Consumed++
	q.NextSerial++
	want := *old
	want.Events = &q
	want.Scheduler = h.Scheduler
	want.Stage = NativeSourceStageDispatch
	want.Generation++
	want.EnteredRevision, want.EnteredSequence = admitted.Revision, admitted.EventSequence
	return reflect.DeepEqual(&want, h)
}
