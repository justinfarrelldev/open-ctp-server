package engine

// Run the actual NewTurnCount::EndTurn230 global Pollution::BeginTurn, AFTER
// enqueueing next Begin and AFTER StartNewYear's EndRound when neutral0 was
// selected. Source rounds and server phase epochs meet here; neither an old
// cache nor a serialized callback reference grants this processing scope.
func (s *nativeSourceResolutionSession) runSourceWorldBegin(ref NativeSourceCallbackReference, turn int) error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err = ValidateNativeSourceCallbackReference(*trial.state, ref, NativeSourceCallbackWorldBegin, trial.actor); err != nil {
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
	if err = beginNativeWorldEcology(trial.ctx, trial.state, trial.actor, turn, afterAnnual); err != nil {
		return err
	}
	if err = unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
