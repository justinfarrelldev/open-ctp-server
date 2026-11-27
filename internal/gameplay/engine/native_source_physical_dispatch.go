package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only the ONE currently draining private session may execute a typed physical
// event. This never certifies an unfinished country/diplomatic parent callback.
func (s *nativeSourceResolutionSession) runPhysicalEvent() error {
	trial, check, err := s.physicalTileCallbackTrial()
	if err != nil {
		return err
	}
	if err = trial.runOwnedPhysicalEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

// Called only on the complete owned callback trial, never the borrowed roots.
func (s *nativeSourceResolutionSession) runOwnedPhysicalEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.state.NativePhysicalOrderError != nil {
		if s.state.NativePhysicalOrderError != nil {
			return s.state.NativePhysicalOrderError
		}
		return ErrNativeSourceFrameUnavailable
	}
	frontier := s.state.NativeSourceTurn.Events
	current := frontier.Current
	if current == nil || current.Actor != s.actor || frontier.SelectedActor != s.actor || frontier.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	var callback NativeSourceCallbackKind
	switch current.Kind {
	case NativeSourceEventKillTile:
		callback = NativeSourceCallbackKillTile
	case NativeSourceEventResetMovement:
		if !nativeSourcePlayerScriptsExclude(s.runtime, "ResetAllMovement") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		callback = NativeSourceCallbackResetMovement
	default:
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ref, err := s.dispatchReference(callback)
	if err != nil {
		return err
	}
	if current.PlayerRound != ref.PlayerRound {
		return ErrNativeSourceFrameUnavailable
	}
	// Completion's new between-event frame must be available BEFORE effects.
	if s.state.NativeSourceTurn.Generation == math.MaxUint64 || frontier.Consumed == math.MaxUint64 {
		return fmt.Errorf("physical source event completion exhausted")
	}
	switch current.Kind {
	case NativeSourceEventKillTile:
		err = killNativeTileInTrial(s.ctx, s.state, s.runtime, current.SubjectID)
	case NativeSourceEventResetMovement:
		err = resetNativeSourceUnitsInTrial(s.ctx, s.state, s.actor, s.runtime)
	}
	if err != nil {
		return err
	}
	if s.state.NativePhysicalOrderError != nil {
		return s.state.NativePhysicalOrderError
	}
	if current.Kind == NativeSourceEventResetMovement {
		// PlayerEvent.cpp240–252 clears current loss counts AFTER the full
		// ResetAllMovement kernel. Decayed/cumulative defeat history is distinct.
		n := nationForID(s.state, nationForPlayer(*s.state, s.actor))
		if n == nil {
			return ErrNativeSourceFrameUnavailable
		}
		if n.PeaceMovement != nil {
			next := *n.PeaceMovement
			next.UnitsLostHome, next.UnitsLostOverseas = 0, 0
			n.PeaceMovement = &next
			if next == (PeaceMovementState{}) {
				n.PeaceMovement = nil
			}
		}
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	return s.finishOwnedEvent()
}

// Last write in a detached callback. No pre-finish scheduler pointer is
// retained by its handler; only the finished world can be published.
func (s *nativeSourceResolutionSession) finishOwnedEvent() error {
	return s.finishSourceEventCandidate(s.state.Phase.Turn, privateEventWriterTurn, nil)
}

// Shared completion frontier ONLY; callers have already bound their ACTUAL
// current handler/body and checked capacity BEFORE effects. It grants no body.
func (s *nativeSourceResolutionSession) finishCurrentSourceEvent() error {
	if s == nil || s.state == nil {
		return ErrNativeSourceFrameUnavailable
	}
	return s.finishCurrentSourceEventAtTurn(s.state.Phase.Turn)
}

// Only the real neutral End→first normal Begin producer can cross the server
// phase epoch. End callbacks retain their original frame; the new Begin was
// queued for the next epoch. No all-player annual simulator/reset runs here.
func (s *nativeSourceResolutionSession) finishCurrentSourceEventAtTurn(turn int) error {
	return s.finishSourceEventCandidate(turn, cloneNativeSourceTurn, nil)
}

func (s *nativeSourceResolutionSession) finishSourceEventCandidate(turn int, clone func(*NativeSourceTurnState) *NativeSourceTurnState, publish fifoHeaderPublisher) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.state.NativeSourceTurn.Events.Current == nil || s.state.NativeSourceTurn.Generation == math.MaxUint64 || s.state.NativeSourceTurn.Events.Consumed == math.MaxUint64 {
		return ErrNativeSourceFrameUnavailable
	}
	// No published callback token survives consumption. This stage grants neither
	// physical-body nor source-callback authority; the next queue head must enter.
	header := clone(s.state.NativeSourceTurn)
	header.Events.Consumed++
	header.Events.Current = nil
	header.Generation++
	header.Stage, header.Actor = NativeSourceStageDispatch, header.Events.SelectedActor
	header.EnteredRevision, header.EnteredSequence = s.state.Revision, s.state.EventSequence
	candidate := *s.state
	candidate.NativeSourceTurn = header
	if turn != s.state.Phase.Turn {
		current := s.state.NativeSourceTurn.Events.Current
		actor, known := playerByIDValue(*s.state, current.Actor)
		if turn != s.state.Phase.Turn+1 || !known || actor.NativeIndex == nil || *actor.NativeIndex != 0 || current.Kind != NativeSourceEventEndTurn || current.Callback != NativeSourceCallbackWorldBegin || len(header.Events.Queue) != 1 || header.Events.Queue[0].Kind != NativeSourceEventBeginTurn || header.Events.Queue[0].Turn != turn || s.state.Pollution == nil || s.state.Pollution.Native == nil || s.state.Pollution.Native.EndTurn != s.state.Phase.Turn || s.state.Pollution.Native.SourceEnd == nil {
			return ErrNativeSourceFrameUnavailable
		}
		if !s.runtime.PollutionDisabled && (s.state.Pollution.Native.BeginTurn != turn || !containsString(s.state.Pollution.Native.BeginActors, header.Events.SelectedActor)) {
			return ErrNativeSourceFrameUnavailable
		}
		candidate.Phase.Turn = turn
		candidate.Phase.ResolutionLocked = false
		header.Turn = turn
	}
	if publish != nil && turn == s.state.Phase.Turn {
		return publish(s.state, header, s.runtime)
	}
	if turn == s.state.Phase.Turn && s.ctx == context.Background() && s.dispatchAdmission.active() {
		return s.dispatchAdmission.publishWriterHeader(s.state, header, s.runtime)
	}
	if err := validateNativeSourceTurn(candidate, s.runtime); err != nil {
		return err
	}
	s.state.NativeSourceTurn = header
	s.state.Phase = candidate.Phase
	return nil
}

// Entry detached and writer-normalized the whole header in this iteration.
// The empty body only read its callback. Nothing can observe that intermediate
// writer or retain it across a poll. Transfer its scheduler, never an arbitrary
// current header from dispatcher ingress, a factory or a previous iteration.
func (s *nativeSourceResolutionSession) finishEmptyEnteredEvent(entered *NativeSourceTurnState) error {
	if entered == nil || entered != s.state.NativeSourceTurn || s.ctx != context.Background() {
		return s.finishCurrentSourceEvent()
	}
	pinned, err := readOnlyRuntimeForState(*s.state)
	if err != nil || !rules.EqualRuntimeRules(pinned, s.runtime) {
		return s.finishCurrentSourceEvent()
	}
	return s.finishSourceEventCandidate(s.state.Phase.Turn, clonePrivateEventFrontier, publishEmptyEventCompletion)
}

func publishEmptyEventCompletion(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
	// This writer only cleared Current, incremented Consumed and entered Dispatch.
	// These events cannot be an army birth, pending Sort or PlayerBegin witness.
	current := world.NativeSourceTurn.Events.Current
	empty := current.Kind == NativeSourceEventWormholeTurn || current.Kind == NativeSourceEventPlayerPatience || current.Kind == NativeSourceEventBeginEndGame
	return publishFIFOHeader(world, h, r, 0, empty)
}
