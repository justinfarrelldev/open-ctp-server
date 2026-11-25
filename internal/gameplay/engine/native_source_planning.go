package engine

import (
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A non-selected human can submit an early-end intent at a quiescent hybrid
// planning frontier. It does not run the selected actor's callbacks or grant
// authority for any ordinary body. The policy still checks eligibility.
func nativeHybridUnselectedEarlyEnd(state State, command Command) bool {
	if state.Phase.Mode != turns.ModeHybrid || (state.Policy.Stage != "" && state.Policy.Stage != turns.StagePlanning) || command.Type != CommandRoundComplete || command.AI != nil {
		return false
	}
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.SelectedActor == command.ActorPlayerID || h.Events.Current != nil || len(h.Events.Queue) != 0 || h.Events.Pause != "" {
		return false
	}
	d := h.Director
	if d == nil || d.Held != nil || d.End != nil || len(d.Queue) != 0 || d.GameActions == nil || d.GameActions.Count != 0 || d.GameActions.EndTurnRequested {
		return false
	}
	player, known := playerByIDValue(state, command.ActorPlayerID)
	return known && player.Controller == ControllerHuman
}

// The ordinary queue has been replayed at the old source year, with each body
// either executed or rejected. This branch joins only a same-year handoff from
// a human who has no conflict subturn to the next source slot (also human).
func continueNativeSourcePlanningReplay(state *State, before, after turns.State, retainedEarlyEnds []string, command Command, runtime *rules.RuntimeRules, sources Sources) error {
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || before.Mode != turns.ModeHybrid || before.Stage != turns.StagePlanning || after.Stage != turns.StageConflict || after.Turn != before.Turn || state.Phase.Turn != before.Turn || state.Terminal.Ended || !state.Phase.ResolutionLocked || len(state.Policy.Queue) != 0 || sources.nativeParticipantProgress != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if trace := state.AIObservationTrace; trace == nil || trace.physicalQueue == nil || len(trace.physicalQueue) != 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, n := range state.Nations {
		// A queued intent cannot be completed merely because replay removed it
		// from the policy queue. Its source-specific outcome consumer is unjoined.
		if n.NativeParticipant != nil && n.NativeParticipant.Pending != nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	actor := h.Events.SelectedActor
	from, known := playerByIDValue(*state, actor)
	if !known || from.Controller != ControllerHuman || from.NativeIndex == nil || *from.NativeIndex <= 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// Read the selected human's early-end intent, not the identity of the final
	// closer or the policy's old ActiveIndex. Leave also adds an early-end
	// marker; a queued departure is not the source End request joined here.
	if from.TakeoverPending || (!slices.Contains(retainedEarlyEnds, actor) && (command.ActorPlayerID != actor || command.Type != CommandRoundComplete)) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, component := range after.Components {
		if slices.Contains(component, actor) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	nextActor := after.ActivePlayer()
	next, known := playerByIDValue(*state, nextActor)
	if !known || next.Controller != ControllerHuman || next.NativeIndex == nil || *next.NativeIndex <= *from.NativeIndex {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// Like the existing sequential handoff, keep the actual queued Begin (and
	// any older End tails) for the selected human's next Apply, which must drain
	// them before it may execute their conflict command.
	return runNativeSourceEndHandoff(sources.context, state, actor, nextActor, before.Turn, runtime, sources)
}
