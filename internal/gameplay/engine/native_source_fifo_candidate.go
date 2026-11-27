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
	return publishFIFOHeader(world, h, r, fifoEntryDelta(*world, h))
}

func publishFIFOHeader(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules, closedDelta bool) error {
	next := *world
	next.NativeSourceTurn = h
	if !closedDelta || !schedulerFIFOWithoutProposals(*world) {
		if err := validateNativeSourceTurn(next, r); err != nil {
			return err
		}
	} else if err := validateFIFOOnlyCandidate(next, r); err != nil {
		return err
	}
	world.NativeSourceTurn = h
	return nil
}

// Compare complete writer images (including nil/empty normalization). The
// actor and selected participant stay fixed. Admission of the new callback,
// subject and queue is still performed by validateNativeSourceEvents.
func fifoEntryDelta(s State, h *NativeSourceTurnState) bool {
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
	return reflect.DeepEqual(&want, h)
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
	var producers *exploreSweepProducers
	for index, slot := range next.NativeSourceTurn.Scheduler.Slots {
		if index != participantSlot {
			if !schedulerMatchingNeedsFIFO(slot.Work) {
				continue
			}
			if participantSlot >= 0 && beginIndependentMoveBatch(slot.Work.Matching) {
				continue
			}
		}
		program, err := r.NativeController.Program()
		if err != nil {
			return err
		}
		catalog := newSchedulerCatalogScan(program)
		if producers == nil {
			producers = new(exploreSweepProducers)
		}
		prep := nativeExploreStaticPreparation{producers: producers, runtime: r, rulesHash: next.Rules.ContentHash, scanProgram: program}
		if err := validateSchedulerSlotWork(next, index, slot, r, program.RecordIDs("Goal"), &catalog, &prep, nil); err != nil {
			return err
		}
	}
	return nil
}

// PlayerEvent.cpp's three headless phase tails have one mandatory AddEvent
// at TAIL and no intervening world effect. Compare against the admitted
// pre-insertion writer: validating the insertion's FIFO alone was not a new
// scheduler admission. In particular a nil/empty history rewrite falls back.
func phaseTailDelta(admitted State, h *NativeSourceTurnState) bool {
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
	want.Stage = NativeSourceStageDispatch
	want.Generation++
	want.EnteredRevision, want.EnteredSequence = admitted.Revision, admitted.EventSequence
	return reflect.DeepEqual(&want, h)
}
