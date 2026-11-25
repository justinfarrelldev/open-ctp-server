package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"math"
)

// A future server-frame annotation is permitted only while its actual neutral
// End producer is CURRENT. Player/round are the real BeginTurn GEV arguments.
// The End finalizer advances the phase and consumes that producer atomically.
func nativeSourcePendingWrapBegin(state State, event NativeSourceEvent) bool {
	if state.Phase.Turn < 1 || state.Phase.Turn >= math.MaxInt32 {
		return false
	}
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.Current == nil || event.Kind != NativeSourceEventBeginTurn || event.Turn != state.Phase.Turn+1 || event.Actor != h.Events.SelectedActor {
		return false
	}
	current := h.Events.Current
	if current.Kind != NativeSourceEventEndTurn || (current.Callback != NativeSourceCallbackEnqueueBegin && current.Callback != NativeSourceCallbackWorldBegin) || current.PlayerRound != int32(state.Phase.Turn) {
		return false
	}
	from, known := playerByIDValue(state, current.Actor)
	if !known || from.NativeIndex == nil || *from.NativeIndex != 0 {
		return false
	}
	next, known := playerByIDValue(state, event.Actor)
	if !known || next.NativeIndex == nil || *next.NativeIndex <= 0 {
		return false
	}
	for _, p := range state.Players {
		if p.Lifecycle != PlayerActive {
			continue
		}
		if p.NativeIndex == nil {
			return false
		}
		if *p.NativeIndex > 0 && *p.NativeIndex < *next.NativeIndex {
			return false
		}
	}
	n := nationForID(&state, next.NationID)
	return n != nil && n.NativeParticipant != nil && n.NativeParticipant.SourceRound != nil && *n.NativeParticipant.SourceRound == int32(state.Phase.Turn) && event.PlayerRound == int32(event.Turn)
}

func nativeSourceClosedActorWrap(before, after turns.State, command Command, resolved turns.Result, worldCallbacksAvailable bool) bool {
	// No hostile/planning queue replay, other mode or terminal/year simulator is
	// waived. This branch owns only the actual sequential/long-turn source PASS.
	return worldCallbacksAvailable && command.Type == CommandPass && (before.Mode == turns.ModeSequential || before.Mode == turns.ModeLongTurn) && resolved.Resolved && len(resolved.ResolvedCommands) == 0 && after.Turn == before.Turn+1 && after.ActiveIndex != before.ActiveIndex
}
