package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

func validateNativeSourceCountryInvocation(state State, cursor *NativeParticipantCursor) error {
	if cursor.Invocation == 1 && cursor.Turn == cursor.Genesis.Turn {
		return nil
	}
	if cursor.Turn <= cursor.Genesis.Turn || cursor.Invocation != uint64(cursor.Turn-cursor.Genesis.Turn)+1 || cursor.SourceRound == nil || *cursor.SourceRound < 1 {
		return fmt.Errorf("native participant has no admitted source begin progression")
	}
	n := nationForID(&state, nationForPlayer(state, cursor.PlayerID))
	h := state.NativeSourceTurn
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TurnFlags == nil || h == nil || h.Events == nil || h.Version != rules.NativeTurnLifecycleVersion || state.AIControl == nil {
		return ErrNativeSourceFrameUnavailable
	}
	flags := n.NativeEconomy.TurnFlags
	if ref := flags.LastBegin; ref != nil && ref.ParticipantInvocation == cursor.Invocation && ref.FrameTurn == cursor.Turn && ref.PlayerRound == *cursor.SourceRound && ref.Actor == cursor.PlayerID && ref.EventActor == cursor.PlayerID && ref.EventKind == NativeSourceEventBeginTurn && ref.Callback == NativeSourceCallbackPlayerBegin && ref.CallbackOrdinal == 0 && ref.MatchCycle == 0 && ref.FrameStage == NativeSourceStageCallback && ref.Version == rules.NativeSourceEventsVersion && ref.SubjectID == "" && ref.ProgramHash == state.AIControl.CatalogHash && ref.NativeIdentityHash == cursor.NativeIdentityHash && ref.RulesHash == state.Rules.ContentHash && ref.FrameGeneration > 0 && ref.FrameGeneration <= h.Generation && ref.EventSerial > 0 && ref.EventSerial < h.Events.NextSerial {
		return nil
	}
	// The real Begin entry has incremented the cursor, but Player.Begin's flag
	// writer has not run yet. Only that exact current entry admits this interval.
	event := h.Events.Current
	if event != nil && event.Kind == NativeSourceEventBeginTurn && event.Actor == cursor.PlayerID && event.PlayerRound == *cursor.SourceRound && event.Turn == cursor.Turn && event.Callback == NativeSourceCallbackPlayerBegin && event.CallbackOrdinal == 0 && h.Stage == NativeSourceStageCallback && h.Actor == cursor.PlayerID && h.Events.SelectedActor == cursor.PlayerID && event.CallbackFrameGeneration == h.Generation && flags.LastEnd != nil && flags.LastEnd.ParticipantInvocation == cursor.Invocation-1 && flags.LastEnd.Actor == cursor.PlayerID && flags.LastEnd.FrameTurn == cursor.Turn-1 && flags.LastEnd.NativeIdentityHash == cursor.NativeIdentityHash && flags.LastEnd.PlayerRound+1 == *cursor.SourceRound && flags.IsTurnOver {
		return nil
	}
	return ErrNativeSourceFrameUnavailable
}

// A new policy invocation belongs to the actual queued Player.BeginTurn entry,
// not a load/read, phase resolver, current census, or annual all-player reset.
// Preserve retained source strategies/history; only the per-invocation cursor
// restarts. SourceRound itself is assigned by the same real Begin event.
func beginNativeSourceInvocation(state State, cursor *NativeParticipantCursor, event NativeSourceEvent) error {
	if cursor == nil || cursor.SourceRound == nil || event.Kind != NativeSourceEventBeginTurn || event.Actor != cursor.PlayerID {
		return ErrNativeSourceFrameUnavailable
	}
	if *cursor.SourceRound == 0 {
		return nil
	} // first actual Begin uses the birth invocation
	if cursor.Invocation == math.MaxUint64 || cursor.Turn != event.Turn-1 || event.Turn != state.Phase.Turn || cursor.Phase != NativeParticipantPhaseMap || cursor.Pending != nil {
		return ErrNativeSourceFrameUnavailable
	}
	n := nationForID(&state, nationForPlayer(state, event.Actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TurnFlags == nil {
		return ErrNativeSourceFrameUnavailable
	}
	flags := n.NativeEconomy.TurnFlags
	if !flags.IsTurnOver || flags.LastEnd == nil || flags.LastEnd.Actor != event.Actor || flags.LastEnd.PlayerRound != *cursor.SourceRound || flags.LastEnd.ParticipantInvocation != cursor.Invocation || flags.LastEnd.FrameTurn != cursor.Turn {
		return ErrNativeSourceFrameUnavailable
	}
	cursor.Invocation++
	cursor.Turn = event.Turn
	cursor.Phase = NativeParticipantPhaseBegin
	return nil
}
