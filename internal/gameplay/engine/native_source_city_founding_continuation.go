package engine

import "context"

// The accepted physical founding body has returned; only now may its globally
// queued Initialize tails run. This is an actual engine continuation, not a
// load/query repair or a claim that any callback already executed.
func finishNativeSourceFoundingContinuation(state *State, command Command, sources Sources) error {
	if command.Type != CommandFoundCity || sources.nativeSourceSession == nil {
		return nil
	}
	if sources.nativeParticipantProgress != nil && sources.nativeParticipantProgress.origin != nil {
		ref := sources.nativeParticipantProgress.origin.scope.SourceCallback
		if ref != nil && ref.Callback == NativeSourceCallbackMatchResources {
			if nativeSourceQueuedFounding(*state, command) {
				return nil
			}
			return finishNativeSourceMatchedFoundingBody(*state, sources.nativeParticipantProgress, "city.founded")
		}
	}
	origin := sources.nativeSourceSession
	if origin.runtime == nil || !nativeSourceTurnSelected(origin.runtime) {
		return nil
	}
	if origin.command == nil || origin.command.ID != command.ID || origin.command.Type != command.Type || origin.actor != command.ActorPlayerID || origin.purpose != nativeParticipantExecute || origin.processing {
		return ErrNativeSourceFrameUnavailable
	}
	ctx := sources.context
	if ctx == nil {
		ctx = context.Background()
	}
	bound := *origin
	bound.state, bound.ctx, bound.sources = state, ctx, sources
	if err := bound.check(); err != nil {
		return err
	}
	if state.NativeSourceTurn.Stage != NativeSourceStagePhysicalResolution || state.NativeSourceTurn.Events.Current != nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := enterNativeSourceFrameContext(ctx, state, NativeSourceStageDispatch, command.ActorPlayerID, bound.runtime); err != nil {
		return err
	}
	if admitted, err := bound.runInline(); err != nil {
		return err
	} else if admitted != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}
