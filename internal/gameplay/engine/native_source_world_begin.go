package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// WorldBegin may execute a disaster, including city and cargo deaths. Keep a
// complete field-codec fork, not a loan of the map or scheduler. In the owned
// End handoff no borrowed code can access either root while the kernel runs.
func (s *nativeSourceResolutionSession) worldBeginTrial() (*nativeSourceResolutionSession, func() error, error) {
	if s != nil && s.ownsEndHandoff && s.canUseActorSavepoint() && !s.sources.actorWriter.tiles.escaped && s.state.AIObservationTrace == nil {
		s.revokeTileReadLease()
		world, pinned, err := s.copyCallbackInputs(readOnlyRuntimeForState, copyOwnedStateFields)
		if err == nil {
			return &nativeSourceResolutionSession{state: world, runtime: pinned, ctx: context.Background(), actor: s.actor, purpose: s.purpose, processing: true, dispatchAdmission: s.dispatchAdmission}, nil, nil
		}
	}
	// On a codec/rules failure, the guard's original encode error comes first.
	return s.ownedCallbackTrial()
}

// Run the actual NewTurnCount::EndTurn230 global Pollution::BeginTurn, AFTER
// enqueueing next Begin and AFTER StartNewYear's EndRound when neutral0 was
// selected. Source rounds and server phase epochs meet here; neither an old
// cache nor a serialized callback reference grants this processing scope.
func (s *nativeSourceResolutionSession) runSourceWorldBegin(ref NativeSourceCallbackReference, turn int) error {
	trial, unchanged, err := s.worldBeginTrial()
	if err != nil {
		return err
	}
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err = trial.compareDispatchReference(ref, NativeSourceCallbackWorldBegin, trial.actor); err != nil {
		return err
	}
	h := trial.state.NativeSourceTurn
	if h.Events.Current == nil || len(h.Events.Queue) == 0 || trial.state.Pollution == nil || trial.state.Pollution.Native == nil {
		return ErrNativeSourceFrameUnavailable
	}
	begin := h.Events.Queue[len(h.Events.Queue)-1]
	if begin.Kind != NativeSourceEventBeginTurn || begin.Actor != trial.actor || begin.Turn != turn {
		return ErrNativeSourceFrameUnavailable
	}
	// City.EndTurn may have enqueued real paid BuyFront tails BEFORE this
	// next Begin. Global Begin runs now, not after draining those older tails.
	// Preserve them exactly; never admit arbitrary work or silently reorder it.
	for _, tail := range h.Events.Queue[:len(h.Events.Queue)-1] {
		if tail.Kind != NativeSourceEventBuyFront || tail.Actor != ref.EventActor || tail.Turn != trial.state.Phase.Turn || tail.Serial >= begin.Serial {
			return ErrNativeSourceFrameUnavailable
		}
		if err := nativeSourceBuyFrontInputs(*trial.state, tail, trial.runtime); err != nil {
			return err
		}
	}
	cache := trial.state.Pollution.Native
	afterAnnual := false
	if turn == trial.state.Phase.Turn+1 {
		if !nativeSourcePendingWrapBegin(*trial.state, begin) || cache.EndTurn != trial.state.Phase.Turn || cache.SourceEnd == nil {
			return ErrNativeSourceFrameUnavailable
		}
	} else if turn == trial.state.Phase.Turn {
		if cache.EndTurn == turn {
			p, known := playerByIDValue(*trial.state, trial.actor)
			end := cache.SourceEnd
			if !known || p.NativeIndex == nil || *p.NativeIndex != 0 || end == nil || end.EventSerial != ref.EventSerial || end.EventActor != ref.EventActor || end.Actor != ref.Actor || end.PlayerRound != ref.PlayerRound || end.CallbackOrdinal != 3 || ref.CallbackOrdinal != 5 || end.FrameGeneration >= ref.FrameGeneration {
				return ErrNativeSourceFrameUnavailable
			}
			expected := *end
			expected.Callback, expected.CallbackOrdinal, expected.FrameGeneration = ref.Callback, ref.CallbackOrdinal, ref.FrameGeneration
			if expected != ref {
				return ErrNativeSourceFrameUnavailable
			}
			afterAnnual = true
		}
	} else {
		return ErrNativeSourceFrameUnavailable
	}
	// The trial just ran the field codec on the complete graph. If
	// its input and output agree exactly, a second copy cannot change any
	// representation. The checks above are reads. Only this private trial is
	// disposable on failure; a public ecology call still needs its own fork.
	prepareTrial := canonicalClone
	if s.ctx == context.Background() && s.state.AIObservationTrace == nil && sameCodecWorld(*s.state, *trial.state) {
		var admitted *rules.RuntimeRules
		if unchanged == nil {
			// compareDispatchReference admitted the actual fork above. Nothing
			// but reads of that fork precedes preparation; Background cannot
			// interpose a writer. Reopen every non-turn invariant as before.
			admitted = trial.runtime
		}
		prepareTrial = func(state State) (State, error) { return normalizeOwnedWorldBegin(state, admitted) }
	}
	if err = beginNativeWorldEcology(trial.ctx, trial.state, trial.actor, turn, afterAnnual, prepareTrial); err != nil {
		return err
	}
	if unchanged != nil {
		if err = unchanged(); err != nil {
			return err
		}
	}
	*s.state = *trial.state
	return nil
}

func normalizeOwnedWorldBegin(state State, admittedTurn *rules.RuntimeRules) (State, error) {
	var err error
	if admittedTurn != nil {
		err = validateStateAfterSourceTurn(state, admittedTurn, true)
	} else {
		err = ValidateState(state)
	}
	if err != nil {
		return State{}, err
	}
	if err := normalizeState(&state); err != nil {
		return State{}, err
	}
	return state, nil
}
