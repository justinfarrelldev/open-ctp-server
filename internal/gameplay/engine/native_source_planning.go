package engine

import (
	"fmt"
	"math"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// An unselected human can submit an intent at a quiescent planning frontier.
// Intent acceptance runs neither the selected actor's callbacks nor a body for
// the submitting actor. The policy still checks eligibility.
func nativeUnselectedEarlyEnd(state State, command Command) bool {
	if !nativePlanningStage(state) || command.Type != CommandRoundComplete || command.AI != nil || (state.Phase.Mode != turns.ModeHybrid && nativePlanningQuorumNeutral(state) == "") {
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
// either executed or rejected. Only real retained End intents may continue it.
func continueNativeSourcePlanningReplay(state *State, before, after turns.State, retainedEarlyEnds []string, command Command, runtime *rules.RuntimeRules, sources Sources) error {
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || before.Stage != turns.StagePlanning || state.Phase.Turn != before.Turn || state.Terminal.Ended || !state.Phase.ResolutionLocked || len(state.Policy.Queue) != 0 || sources.nativeParticipantProgress != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if trace := state.AIObservationTrace; trace == nil || trace.physicalQueue == nil || len(trace.physicalQueue) != 0 || nativeSourceHasPendingOutcome(*state) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if after.Stage == turns.StagePlanning && after.Turn == before.Turn+1 {
		return continueNativeSourcePlanningYear(state, before, after, retainedEarlyEnds, command, runtime, sources)
	}
	if before.Mode != turns.ModeHybrid || after.Stage != turns.StageConflict || after.Turn != before.Turn {
		return ErrNativeSourceTurnCallbacksUnavailable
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
	if from.TakeoverPending || !nativePlanningRoundComplete(retainedEarlyEnds, actor, command) {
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

func nativePlanningStage(state State) bool {
	return (state.Phase.Mode == turns.ModeSimultaneous || state.Phase.Mode == turns.ModeHybrid) && (state.Policy.Stage == "" || state.Policy.Stage == turns.StagePlanning)
}

// Neutral 0 has a real source turn but no human planning intent. Remove it only
// from this projection's quorum, never from the canonical source actor order.
// A hybrid war involving neutral cannot be projected as a human-only conflict.
func nativePlanningQuorumNeutral(state State) string {
	if !nativePlanningStage(state) {
		return ""
	}
	neutral, humans, ais := nativePlanningRoster(state)
	if humans == 0 || ais != 0 {
		return ""
	}
	if state.Phase.Mode == turns.ModeHybrid {
		for _, war := range state.Policy.Wars {
			if war.A == neutral || war.B == neutral {
				return ""
			}
		}
	}
	return neutral
}

func nativePlanningYearNeutral(state State) string {
	if state.Phase.Mode == turns.ModeHybrid && len(state.Policy.Wars) != 0 {
		return ""
	}
	return nativePlanningQuorumNeutral(state)
}

func nativePlanningPolicyState(state State, runtime *rules.RuntimeRules) turns.State {
	policy := state.AsTurnPolicyState()
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return policy
	}
	if nativePlanningStage(state) && nativeMixedPlanning(state) {
		policy.SourceOrderedPlanning = true
		for i := range policy.Players {
			player, _ := playerByIDValue(state, policy.Players[i].ID)
			policy.Players[i].Eligible = player.Controller == ControllerHuman
		}
	} else if neutral := nativePlanningQuorumNeutral(state); neutral != "" {
		for i := range policy.Players {
			if policy.Players[i].ID == neutral {
				policy.Players[i].Eligible = false
				break
			}
		}
	}
	return policy
}

func nativeSourceHasPendingOutcome(state State) bool {
	for _, n := range state.Nations {
		// Dequeuing a policy intent does not consume its source outcome.
		if n.NativeParticipant != nil && n.NativeParticipant.Pending != nil {
			return true
		}
	}
	return false
}

func nativePlanningRoundComplete(retainedEarlyEnds []string, actor string, command Command) bool {
	return slices.Contains(retainedEarlyEnds, actor) || (command.ActorPlayerID == actor && command.Type == CommandRoundComplete && command.AI == nil)
}

func continueNativeSourcePlanningYear(state *State, before, after turns.State, retainedEarlyEnds []string, command Command, runtime *rules.RuntimeRules, sources Sources) error {
	neutral := nativePlanningYearNeutral(*state)
	h := state.NativeSourceTurn
	order := state.Phase.ActivePlayerOrder
	if neutral == "" || before.Turn >= math.MaxInt32 || command.Type != CommandRoundComplete || command.AI != nil || after.ActiveIndex != 0 || h == nil || h.Events == nil || h.Events.SelectedActor != order[0] {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, actor := range order[:len(order)-1] {
		if !nativePlanningRoundComplete(retainedEarlyEnds, actor, command) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	for i, actor := range order[:len(order)-1] {
		if i != 0 {
			if err := drainNativePlanningHumanBegin(state, actor, runtime, sources); err != nil {
				return fmt.Errorf("source planning Begin %s: %w", actor, err)
			}
			if state.Terminal.Ended {
				return nil
			}
		}
		if err := runNativeSourceEndHandoff(sources.context, state, actor, order[i+1], before.Turn, runtime, sources); err != nil {
			return err
		}
		if state.Terminal.Ended {
			return nil
		}
	}
	// The last human End actually ran StartNewYear and enqueued neutral Begin.
	// Keep this epoch until neutral's own source-produced End (no simulated PASS).
	state.Policy.Recalculations = before.Recalculations
	state.Phase.ActivePlayerIndex = len(order) - 1
	return nil
}

// Drain a selected human's actual Begin and its queued tails without lending
// the closer's command or work to another actor. The observer factory may
// compute pure results but cannot admit an ordinary body without a submission.
func drainNativePlanningHumanBegin(state *State, actor string, runtime *rules.RuntimeRules, sources Sources) error {
	sources.nativeSourceSession = nil
	begin := nativeSourceResolutionSession{ctx: sources.context, state: state, actor: actor, runtime: runtime, sources: sources, purpose: nativeParticipantExecute}
	// With no command, the dispatcher returns at the end of CtpAi::BeginTurn.
	// Re-enter to drain its global tails and deferred Director work in order.
	for pass := 0; pass < 2; pass++ {
		admitted, err := begin.runInline()
		if err != nil {
			return err
		}
		if admitted == nil && state.Terminal.Ended && state.Terminal.Reason == nativeWorldUnionVictory {
			return nil
		}
		if admitted != nil || state.Terminal.Ended || nativeSourceHasPendingOutcome(*state) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if len(state.NativeSourceTurn.Events.Queue) == 0 {
			return nil
		}
	}
	return ErrNativeSourceTurnCallbacksUnavailable
}

// NativePlanningAIWorkerActor reports only an actual selected source AI after
// human planning closes. This is a scheduling hint, never body admission.
func NativePlanningAIWorkerActor(state State) (actor string, handled bool) {
	if state.Policy.Stage == turns.StageSourceReplay {
		if !state.Phase.ResolutionLocked || !nativeMixedPlanning(state) {
			return "", true
		}
		index := state.Phase.ActivePlayerIndex
		order := state.Phase.ActivePlayerOrder
		selected := state.NativeSourceTurn.Events.SelectedActor
		player, known := playerByIDValue(state, selected)
		if index < 0 || index >= len(order) || order[index] != selected || !known || player.Controller != ControllerAI {
			return "", true
		}
		return selected, true
	}
	if state.Phase.ResolutionLocked {
		return "", false
	}
	if nativePlanningStage(state) {
		if _, humans, ais := nativePlanningRoster(state); humans != 0 && ais != 0 {
			return "", true
		}
	}
	if nativePlanningQuorumNeutral(state) == "" {
		return "", false
	}
	if actor := nativePlanningNeutralActiveActor(state); actor != "" && nativePlanningYearNeutral(state) == actor {
		return actor, true
	}
	return "", true
}

func nativePlanningNeutralActiveActor(state State) string {
	h := state.NativeSourceTurn
	order := state.Phase.ActivePlayerOrder
	if !nativePlanningStage(state) || h == nil || h.Events == nil || state.Barbarians == nil || state.Phase.ActivePlayerIndex < 0 || state.Phase.ActivePlayerIndex >= len(order) {
		return ""
	}
	actor := h.Events.SelectedActor
	if actor == state.Barbarians.PlayerID && actor == order[state.Phase.ActivePlayerIndex] {
		return actor
	}
	return ""
}

// The replay lock is released after the closing receipt so the existing source
// AI worker can resume neutral 0, but a new planning window is not open yet.
// This guard only allows an attempt; Apply still requires the original work CAS
// and an exact source callback admission for every neutral body.
func nativePlanningNeutralCommandAllowed(state State, neutral string, command Command) bool {
	if command.ActorPlayerID != neutral || command.AI == nil || command.Type == CommandRoundComplete || command.Type == CommandNoop || nativePlanningYearNeutral(state) != neutral || state.Phase.ResolutionLocked || state.Policy.Deadline != nil || len(state.Policy.Queue)+len(state.Policy.EarlyEnds) != 0 || nativeSourceHasPendingOutcome(state) {
		return false
	}
	if state.Pollution == nil || state.Pollution.Native == nil || state.Pollution.Native.SourceEnd == nil {
		return false
	}
	end := state.Pollution.Native.SourceEnd
	order := state.Phase.ActivePlayerOrder
	return end.FrameTurn == state.Phase.Turn && end.Actor == neutral && end.EventActor == order[len(order)-2]
}

func applyNativeSourcePlanningNeutral(state State, command Command, runtime *rules.RuntimeRules, sources Sources) (State, []Event, Result, error) {
	admitted := sources.nativeParticipantProgress
	if admitted == nil || !admitted.callbackBody || admitted.disposition != NativeParticipantPolicyProposeBody {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	if command.Type == CommandPass {
		nextActor := state.Phase.ActivePlayerOrder[0]
		if err := runNativeSourceEndHandoff(sources.context, &state, command.ActorPlayerID, nextActor, state.Phase.Turn+1, runtime, sources); err != nil {
			return State{}, nil, Result{}, err
		}
		state.Phase.ActivePlayerIndex = 0
		state.Policy.Recalculations++
		return finalizeNativeSourceActorEnd(state, command, sources)
	}
	// The source-selected neutral is not a planner. Its exact admitted body
	// returns to the originating callback on this receipt, not to a policy queue.
	event, payload, combat, err := applyValidatedMutation(&state, command, runtime, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	return finalizeApply(state, command, event, payload, combat, sources)
}
