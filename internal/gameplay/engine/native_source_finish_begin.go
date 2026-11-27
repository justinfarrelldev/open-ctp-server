package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This dispatcher is an authoritative headless server, not a retail DirectPlay
// client. Server phase modes are NOT g_network.IsActive. UI selection/autosave,
// game sounds and retail packet synchronization have no canonical server state;
// persistence/transport belong to the enclosing service/CAS. Never accept a
// caller-supplied role flag as authority for completing this source callback.
//
// PlayerEvent.cpp295–387: the contact/war predicate only calls Score::
// AddYearAtPeace, which is literally empty (Score.cpp69). Eliding that pure read
// avoids both inventing score history and reading unnecessary foreign state.
// The non-client FinishBuildPhase TAIL insertion is mandatory and observable.
func (s *nativeSourceResolutionSession) runPhaseTailCallbacks(read callbackInputRead) error {
	return s.runPrivateFIFO(privatePhaseTails, read)
}

func (s *nativeSourceResolutionSession) enteredPhaseTailReference(read callbackInputRead) (NativeSourceCallbackReference, error) {
	current := s.state.NativeSourceTurn.Events.Current
	if current == nil {
		return NativeSourceCallbackReference{}, ErrNativeSourceFrameUnavailable
	}
	return read.reference(s, current.Callback)
}

// Only for private callback trials. Insertion creates the writer image of the
// turn; consumption immediately after it writes only the header and FIFO.
// A phase-tail publisher may check the combined insertion/consumption delta.
func (trial *nativeSourceResolutionSession) appendPrivateTailAndFinish(next NativeSourceEvent, publish fifoHeaderPublisher) error {
	if err := trial.insertPrivateEvent(nativeSourceTail, next); err != nil {
		return err
	}
	return trial.finishSourceEventCandidate(trial.state.Phase.Turn, clonePrivateEventFrontier, publish)
}

func (trial *nativeSourceResolutionSession) finishPrivateInsertedEvent() error {
	return trial.finishSourceEventCandidate(trial.state.Phase.Turn, clonePrivateEventFrontier, nil)
}

// Each phase tail starts with a private codec copy. Its insertion writer may
// replace historical work (including nil/empty changes); it never edits work
// in place. Consumption and entry write only the event header. Reuse the
// previous codec output only for identical writer values, never its replacement
// (a value-equivalent writer copy need not have codec-normalized storage).
func (trial *nativeSourceResolutionSession) renewPhaseTailHeader(before *NativeSourceSchedulerState) error {
	turn := trial.state.NativeSourceTurn
	if trial.ctx != context.Background() || before == nil || !samePhysicalValue(reflect.ValueOf(before), reflect.ValueOf(turn.Scheduler)) {
		return trial.renewOwnedSourceTurn()
	}
	header := *turn
	header.Scheduler = nil
	next, err := copyOwnedSourceTurnFields(&header)
	if err != nil {
		return trial.renewOwnedSourceTurn()
	}
	next.Scheduler = before
	trial.state.NativeSourceTurn = next
	return nil
}

func (trial *nativeSourceResolutionSession) runPhaseTailsInTrial(sourceRef NativeSourceCallbackReference, sourceErr error, scheduler *phaseTailSchedulerRead) error {
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	for {
		current := trial.state.NativeSourceTurn.Events.Current
		if current == nil {
			return ErrNativeSourceFrameUnavailable
		}
		var callback NativeSourceCallbackKind
		var script string
		var next NativeSourceEventKind
		switch current.Kind {
		case NativeSourceEventFinishBegin:
			callback, script, next = NativeSourceCallbackFinishBegin, "FinishBeginTurn", NativeSourceEventFinishBuildPhase
		case NativeSourceEventFinishBuildPhase:
			callback, script, next = NativeSourceCallbackFinishBuildPhase, "FinishBuildPhase", NativeSourceEventStartMovePhase
		case NativeSourceEventStartMovePhase:
			callback, script, next = NativeSourceCallbackStartMovePhase, "StartMovePhase", NativeSourceEventAIFinishBegin
		default:
			return ErrNativeSourceFrameUnavailable
		}
		if !nativeSourcePlayerScriptsExclude(trial.runtime, script) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		ref, pinned, err := trial.callbackDispatchAdmission().reference(*trial.state, trial.actor, callback)
		if err != nil {
			return err
		}
		if sourceErr != nil {
			return sourceErr
		}
		if ref != sourceRef {
			return ErrNativeSourceFrameUnavailable
		}
		// No body writes after this trial's full reference admission. Only the
		// private writer, insertion and consumption run before publication.
		var publish fifoHeaderPublisher
		if trial.ctx == context.Background() && rules.EqualRuntimeRules(pinned, trial.runtime) {
			admitted := *trial.state
			publish = func(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
				return scheduler.publish(admitted, world, h, r)
			}
		}
		before := trial.state.NativeSourceTurn.Scheduler
		if err := trial.appendPrivateTailAndFinish(NativeSourceEvent{Kind: next, Actor: trial.actor}, publish); err != nil {
			return err
		}
		// Only the just-produced FIFO head can continue this three-link chain.
		// A pre-existing tail (even one of the same kind) belongs to the dispatcher.
		q := trial.state.NativeSourceTurn.Events.Queue
		if next == NativeSourceEventAIFinishBegin || len(q) != 1 || q[0].Kind != next || !trial.canContinueCallbackRun() {
			break
		}
		if err := trial.check(); err != nil {
			return err
		}
		if err := trial.beginJustFinishedPrivateEvent(); err != nil {
			return err
		}
		sourceRef, sourceErr = trial.enteredPhaseTailReference(trial.callbackReaderAfterTurnAdmission(true))
		if err := trial.renewPhaseTailHeader(before); err != nil {
			return err
		}
	}
	return nil
}

// Confined to the three headless phase tails in one locked private trial. No
// world or scheduler setter runs between them. Insert, entry and codec renewal
// replace the header and may normalize Work; they never mutate the prior rows.
// Keeping the last *validated writer*, rather than just the latest codec, lets
// the next two completions reuse the writer representation of retired history.
type phaseTailSchedulerRead struct {
	writer *NativeSourceTurnState
}

func (s *phaseTailSchedulerRead) workDelta(admitted State, h *NativeSourceTurnState) (changed, dependent uint32, ok bool) {
	if !phaseTailHeaderDelta(admitted, h) || !schedulerFIFOWithoutProposals(admitted) {
		return 0, 0, false
	}
	base := admitted.NativeSourceTurn
	if s.writer != nil {
		previous := admitted
		previous.NativeSourceTurn = s.writer
		// Only the exact intervening FIFO entry (apart from scheduler codec
		// normalization) can transfer an older writer's live dependencies.
		if fifoEntryHeaderDelta(previous, base) {
			base = s.writer
		}
	}
	// Manual writers may replace an archive seal even when its typed row
	// is identical. Only the row (not the cached wire size or the next
	// projection) is read by slot validation; publication keeps the writer.
	changed, ok = changedFIFOWork(base.Scheduler, h.Scheduler, sameSlotValue)
	if !ok || base.Scheduler == nil {
		return 0, 0, false
	}
	return changed, generationDependentSlots(base), true
}

func (s *phaseTailSchedulerRead) publish(admitted State, world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
	if s == nil {
		closed := phaseTailHeaderDelta(admitted, h) && reflect.DeepEqual(admitted.NativeSourceTurn.Scheduler, h.Scheduler)
		return publishFIFOHeader(world, h, r, 0, closed)
	}
	changed, dependent, ok := s.workDelta(admitted, h)
	next := *world
	next.NativeSourceTurn = h
	if ok {
		if err := validateSchedulerWriterCandidate(next, r, changed, dependent); err != nil {
			return err
		}
	} else if err := validateNativeSourceTurn(next, r); err != nil {
		return err
	}
	world.NativeSourceTurn, s.writer = h, h
	return nil
}
