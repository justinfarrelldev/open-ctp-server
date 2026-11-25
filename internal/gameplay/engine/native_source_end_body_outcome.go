package engine

import "reflect"

// Finalization consumes no serialized completion flag. It verifies that the
// actual ordinary end body wrote its exact PlayerEnd receipt and drained that
// GEV before queuing the next Begin or freezing at the source deadline.
func finishNativeSourceEndBody(state State, admitted *NativeParticipantProgressAdmission, eventType string) error {
	if admitted == nil || admitted.origin == nil || admitted.origin.scope.SourceCallback == nil || admitted.disposition != NativeParticipantPolicyProposeBody || admitted.origin.scope.Command.Type != CommandPass || (eventType != EventNativeActorEnded && eventType != EventTerminal) {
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
	if h == nil || h.Director == nil || h.Director.End != nil || h.Director.GameActions == nil || h.Director.GameActions.Count != 0 || h.Director.GameActions.EndTurnRequested || h.Events == nil || h.Events.Current != nil {
		return ErrNativeSourceFrameUnavailable
	}
	if eventType == EventTerminal {
		if state.Terminal.Ended && state.Terminal.Reason == nativeGaiaVictory {
			gaia := n.NativeEconomy.Gaia
			if state.Terminal.WinningPlayerID != ref.Actor || state.Victory != (VictoryState{WinnerNationID: n.ID, Reason: nativeGaiaVictory}) || h.Events.SelectedActor != ref.Actor || len(h.Events.Queue) != 0 || gaia == nil || gaia.CompletedTurn <= 0 || gaia.CompletedTurn > ref.PlayerRound {
				return ErrNativeSourceFrameUnavailable
			}
			return nil
		}
		if state.Terminal.Ended && state.Terminal.Reason == sourceConquestVictory {
			if len(h.Events.Queue) != 0 || h.Events.SelectedActor != ref.Actor || !nativeConquestRemovalForEnd(state, *ref) {
				return ErrNativeSourceFrameUnavailable
			}
			return nil
		}
		if !state.Terminal.Ended || state.Terminal.Reason != sourceCalendarVictory || h.Events.SelectedActor == ref.Actor || len(h.Events.Queue) != 0 || state.Pollution == nil || state.Pollution.Native == nil || state.Pollution.Native.SourceEnd == nil {
			return ErrNativeSourceFrameUnavailable
		}
		end := state.Pollution.Native.SourceEnd
		if end.EventSerial != ref.EventSerial || end.EventActor != ref.Actor || end.FrameTurn != ref.FrameTurn || end.Actor != h.Events.SelectedActor || end.Callback != NativeSourceCallbackStartNewYear {
			return ErrNativeSourceFrameUnavailable
		}
	} else if state.Terminal.Ended || h.Events.SelectedActor == ref.Actor || len(h.Events.Queue) != 1 || h.Events.Queue[0].Kind != NativeSourceEventBeginTurn || h.Events.Queue[0].Actor != h.Events.SelectedActor {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
