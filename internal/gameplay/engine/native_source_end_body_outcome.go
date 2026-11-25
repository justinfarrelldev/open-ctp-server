package engine

import "reflect"

// Finalization consumes no serialized completion flag. It verifies that the
// actual ordinary end body wrote its exact PlayerEnd receipt and drained that
// GEV before selecting/queuing the next real actor Begin.
func finishNativeSourceEndBody(state State, admitted *NativeParticipantProgressAdmission, eventType string) error {
	if admitted == nil || admitted.origin == nil || admitted.origin.scope.SourceCallback == nil || admitted.disposition != NativeParticipantPolicyProposeBody || admitted.origin.scope.Command.Type != CommandPass || eventType != EventNativeActorEnded {
		return ErrNativeSourceFrameUnavailable
	}
	ref := admitted.origin.scope.SourceCallback
	if ref.EventKind != NativeSourceEventEndTurn || ref.Callback != NativeSourceCallbackPlayerEnd {
		return ErrNativeSourceFrameUnavailable
	}
	n := nationForID(&state, nationForPlayer(state, ref.Actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TurnFlags == nil {
		return ErrNativeSourceFrameUnavailable
	}
	flags := n.NativeEconomy.TurnFlags
	if !flags.IsTurnOver || flags.EndTurnSoon || flags.TerrainPollution || !reflect.DeepEqual(flags.LastEnd, ref) {
		return ErrNativeSourceFrameUnavailable
	}
	h := state.NativeSourceTurn
	if h == nil || h.Director == nil || h.Director.End != nil || h.Director.GameActions == nil || h.Director.GameActions.Count != 0 || h.Director.GameActions.EndTurnRequested || h.Events == nil || h.Events.Current != nil || h.Events.SelectedActor == ref.Actor || len(h.Events.Queue) != 1 || h.Events.Queue[0].Kind != NativeSourceEventBeginTurn || h.Events.Queue[0].Actor != h.Events.SelectedActor {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
