package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The policy does not model the native ring. Admit the exact live roster that
// ChooseNextPlayer can traverse, including real slot 0 after the positive slots.
func nativePlanningRoster(state State) (neutral string, humans, ais int) {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.Barbarians == nil {
		return "", 0, 0
	}
	order := state.Phase.ActivePlayerOrder
	neutral = state.Barbarians.PlayerID
	live := 0
	for _, p := range state.Players {
		if p.Lifecycle == PlayerActive {
			live++
		}
	}
	if len(order) < 2 || len(order) != live || order[len(order)-1] != neutral {
		return "", 0, 0
	}
	last := 0
	for i, id := range order {
		p, known := playerByIDValue(state, id)
		if !known || p.Lifecycle != PlayerActive || p.TakeoverPending || p.NativeIndex == nil {
			return "", 0, 0
		}
		if i == len(order)-1 {
			if *p.NativeIndex != 0 || p.Controller != ControllerAI {
				return "", 0, 0
			}
			break
		}
		if *p.NativeIndex <= last {
			return "", 0, 0
		}
		last = *p.NativeIndex
		switch p.Controller {
		case ControllerHuman:
			humans++
		case ControllerAI:
			ais++
		default:
			return "", 0, 0
		}
	}
	return neutral, humans, ais
}

func nativeMixedPlanning(state State) bool {
	if state.Phase.Mode != turns.ModeSimultaneous && state.Phase.Mode != turns.ModeHybrid {
		return false
	}
	_, humans, ais := nativePlanningRoster(state)
	if humans != 0 && ais != 0 {
		return true
	}
	// Finish an already locked mixed window if its final human or country AI
	// was retired. A game that never had that controller is not a mixed replay.
	if state.Policy.Stage == turns.StageSourceReplay && (humans != 0 || ais != 0) {
		for _, p := range state.Players {
			if p.Lifecycle == PlayerLeft && (humans == 0 && p.Controller == ControllerHuman || ais == 0 && p.Controller == ControllerAI) {
				return true
			}
		}
	}
	return false
}

func nativeMixedPlanningHumanInput(state State, command Command, runtime *rules.RuntimeRules) (deferSource bool, err error) {
	if command.Type == CommandNoop && command.ID == "game-start" && state.Revision == 0 && state.EventSequence == 0 && command.ActorPlayerID == state.NativeSourceTurn.Events.SelectedActor && command.AI == nil {
		return true, nil // initial game receipt, not a planning intent
	}
	player, known := playerByIDValue(state, command.ActorPlayerID)
	if !known || player.Controller != ControllerHuman || command.AI != nil || nativeSourceHasPendingOutcome(state) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	switch command.Type {
	case CommandPass, CommandNoop, CommandLeaveGame, CommandTakeoverAI, CommandEndGame:
		return false, ErrNativeSourceTurnCallbacksUnavailable
	case CommandRoundComplete:
		// The last human close drives the current source actor, not the caller.
		return true, nil
	}
	if state.NativeSourceTurn.Events.SelectedActor != command.ActorPlayerID {
		if immediateManagement(runtime, command) || command.Type == CommandSetWar {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		return true, nil // only queue admission and isolated mechanics preflight
	}
	return false, nil
}

func validateNativeMixedPlanningReplay(state State, runtime *rules.RuntimeRules) error {
	if state.Policy.Stage != turns.StageSourceReplay {
		return nil
	}
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || !nativeMixedPlanning(state) || !state.Phase.ResolutionLocked || state.Policy.Deadline != nil || (state.Phase.Mode != turns.ModeHybrid && len(state.Policy.Components) != 0) || state.Policy.ComponentIndex != 0 || nativeSourceHasPendingOutcome(state) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	order := state.Phase.ActivePlayerOrder
	index := state.Phase.ActivePlayerIndex
	if index < 0 || index >= len(order) || state.NativeSourceTurn.Events.SelectedActor != order[index] {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	humans := make(map[string]bool, len(state.Policy.EarlyEnds))
	for _, player := range state.Players {
		if player.Controller == ControllerHuman && player.Lifecycle == PlayerActive {
			humans[player.ID] = false
		}
	}
	for _, actor := range state.Policy.EarlyEnds {
		closed, known := humans[actor]
		if !known || closed {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		humans[actor] = true
	}
	for _, closed := range humans {
		if !closed {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	members := map[string]bool{}
	for _, component := range state.Policy.Components {
		if len(component) < 2 {
			return ErrNativeSourceFrameUnavailable
		}
		for _, id := range component {
			if members[id] {
				return ErrNativeSourceFrameUnavailable
			}
			members[id] = true
		}
	}
	receipts := map[int64]bool{}
	for _, entry := range state.Policy.Queue {
		command, err := decodeQueuedCommand(turns.Command{ActorID: entry.ActorID, CommandID: entry.CommandID, Payload: entry.Payload})
		if err != nil {
			return err
		}
		if command.AI != nil || command.NativeDiplomaticIntent != nil || command.IdempotencyKey != entry.IdempotencyKey || entry.ReceiptSequence < 1 || entry.ReceiptSequence > state.EventSequence || receipts[entry.ReceiptSequence] {
			return ErrNativeSourceFrameUnavailable
		}
		// Restore the admitted ordering, not caller-supplied priority/subject
		// metadata. Never re-infer an old combat target from current ownership.
		class, subject, target := planningOrderMetadata(command)
		if command.Type == CommandNuclearAttack && runtime.NativeNuclearAttack != nil || command.Type == CommandBombard && state.Phase.Mode == turns.ModeHybrid {
			class = "hostile"
		}
		hostile := class == "hostile"
		if entry.ActionClass != class || entry.UnitOrArmyID != subject || entry.Hostile != hostile || (!hostile && entry.TargetPlayerID != target) || (hostile && state.Phase.Mode == turns.ModeHybrid) {
			return ErrNativeSourceFrameUnavailable
		}
		receipts[entry.ReceiptSequence] = true
		if entry.Kind != turns.CommandAction || !humans[entry.ActorID] || !slices.Contains(order[index:], entry.ActorID) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

// Human bodies remain retained between AI receipts. Only remove the current
// human's segment, preserving the resolver's within-actor order; later bodies
// stay visible only to their owners and participate in normal invalidation.
func replayNativePlanningHuman(state *State, actor string, runtime *rules.RuntimeRules, sources Sources) ([]*BattlePresentation, error) {
	if err := drainNativePlanningHumanBegin(state, actor, runtime, sources); err != nil {
		return nil, fmt.Errorf("source planning Begin %s: %w", actor, err)
	}
	policy := state.AsTurnPolicyState()
	var entries, later []turns.Command
	for _, entry := range policy.Queue {
		if entry.ActorID == actor {
			entries = append(entries, entry)
		} else {
			later = append(later, entry)
		}
	}
	if len(entries) == 0 {
		return nil, nil
	}
	turns.SortCommands(entries)
	policy.Queue = later
	*state = state.WithTurnPolicyState(policy)
	if err := StartNativePhysicalQueueBatch(state, entries); err != nil {
		return nil, err
	}
	var battles []*BattlePresentation
	for _, entry := range entries {
		command, err := decodeQueuedCommand(entry)
		if err != nil {
			return nil, err
		}
		if command.AI != nil || command.NativeDiplomaticIntent != nil || command.Type == CommandPass || command.Type == CommandRoundComplete {
			return nil, ErrNativeSourceFrameUnavailable
		}
		invalidated, err := RetireNativePhysicalQueueEntry(state, entry)
		if err != nil {
			return nil, err
		}
		// Every stored body passed an isolated ordinary preflight at admission.
		// Earlier Begin/body/End work can now invalidate it. Reject privately,
		// without turning failures of the actual source machinery into outcomes.
		if invalidated || preflightPlanningCommand(*state, command, runtime, sources) != nil {
			if err := sources.context.Err(); err != nil {
				return nil, err
			}
			if err := recordRejectedOrderNotification(state, command); err != nil {
				return nil, err
			}
			continue
		}
		bodySources := sources
		bodySources.nativeSourceSession = &nativeSourceResolutionSession{ctx: sources.context, state: state, actor: actor, runtime: runtime, sources: sources, purpose: nativeParticipantExecute, command: &command}
		trial, kind, payload, err := planningCommandTrial(*state, command, runtime, bodySources)
		if err != nil {
			return nil, fmt.Errorf("source planning replay %s: %w", command.ID, err)
		}
		*state = trial
		if kind == EventCombatResolved {
			var body struct{ Presentation *BattlePresentation }
			if err := json.Unmarshal(payload, &body); err != nil {
				return nil, err
			}
			if body.Presentation != nil {
				battles = append(battles, body.Presentation)
			}
		}
	}
	state.AIObservationTrace.physicalQueue = nil
	return battles, nil
}

// Walk consecutive retained human closes. Stop at the next authentic AI Begin;
// only that actor's next ordinary CAS receipt may resume the replay.
func advanceNativePlanningHumans(state *State, runtime *rules.RuntimeRules, sources Sources) ([]*BattlePresentation, error) {
	sources.nativeSourceSession = nil
	sources.nativeParticipantProgress = nil
	var battles []*BattlePresentation
	for !state.Terminal.Ended {
		index := state.Phase.ActivePlayerIndex
		actor := state.Phase.ActivePlayerOrder[index]
		player, _ := playerByIDValue(*state, actor)
		if player.Controller == ControllerAI {
			break
		}
		presentations, err := replayNativePlanningHuman(state, actor, runtime, sources)
		if err != nil {
			return nil, err
		}
		battles = append(battles, presentations...)
		if state.Terminal.Ended || NativePlanningConflictActor(*state, actor) {
			break
		}
		nextActor := state.Phase.ActivePlayerOrder[index+1]
		if err := runNativeSourceEndHandoff(sources.context, state, actor, nextActor, state.Phase.Turn, runtime, sources); err != nil {
			return nil, fmt.Errorf("source planning End %s: %w", actor, err)
		}
	}
	return battles, nil
}

func applyNativeMixedPlanningAI(state State, command Command, runtime *rules.RuntimeRules, sources Sources) (State, []Event, Result, error) {
	admitted := sources.nativeParticipantProgress
	if admitted == nil || !admitted.callbackBody || admitted.disposition != NativeParticipantPolicyProposeBody {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	if command.Type != CommandPass {
		// A source callback cannot yield to another actor while its body is
		// pending. Apply the original submitted body now; never park its work
		// in a planning envelope or accept an order merely because it queued.
		return applyNativeReplayBody(state, command, runtime, sources)
	}

	order := state.Phase.ActivePlayerOrder
	nextIndex := state.Phase.ActivePlayerIndex + 1
	turn := state.Phase.Turn
	if nextIndex == len(order) {
		if turn >= math.MaxInt32 || len(state.Policy.Queue) != 0 {
			return State{}, nil, Result{}, ErrNativeSourceTurnCallbacksUnavailable
		}
		// Only the real neutral End can advance the phase year. Clear the old
		// policy epoch on this owned trial before the source validates the wrap.
		nextIndex, turn = 0, turn+1
		state.Policy.Components = nil
		state.Policy.Stage = turns.StagePlanning
		state.Policy.EarlyEnds = nil
		state.Policy.Recalculations++
	}
	if err := runNativeSourceEndHandoff(sources.context, &state, command.ActorPlayerID, order[nextIndex], turn, runtime, sources); err != nil {
		return State{}, nil, Result{}, err
	}
	if nextIndex == 0 {
		state.Phase.ActivePlayerIndex = 0
		if !state.Terminal.Ended {
			refreshNativePlanningDeadline(&state, sources.Clock.Now())
		}
	}
	if state.Terminal.Ended || nextIndex == 0 {
		return finalizeNativeSourceActorEnd(state, command, sources)
	}
	// Verify the exact End receipt against its immediate queued Begin before
	// advancing any already-closed human successor. Commit work only once.
	if err := finishNativeParticipantBody(&state, admitted, EventNativeActorEnded, sources); err != nil {
		return State{}, nil, Result{}, err
	}
	sources.nativeParticipantProgress = nil
	battles, err := advanceNativePlanningHumans(&state, runtime, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	return finalizeNativePlanningReplay(state, command, EventNativeActorEnded, battles, sources)
}

func finalizeNativePlanningReplay(state State, command Command, eventType string, battles []*BattlePresentation, sources Sources) (State, []Event, Result, error) {
	var payload json.RawMessage
	if state.Terminal.Ended {
		eventType, payload = EventTerminal, terminalPayload(&state)
	} else {
		payload = canonicalPayload(command.Payload)
	}
	applied, events, result, err := finalizeApply(state, command, eventType, payload, nil, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if len(battles) != 0 {
		events[0].BattlePresentations = battles
		if err := admitBattlePresentationEvent(events[0]); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	return applied, events, result, nil
}

// NativePlanningConflictActor is the public timing gate for an external human
// subturn. Other actors' components and queued commands remain private.
func NativePlanningConflictActor(state State, actor string) bool {
	if state.Terminal.Ended || state.Phase.Mode != turns.ModeHybrid || state.Policy.Stage != turns.StageSourceReplay || !state.Phase.ResolutionLocked || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.SelectedActor != actor {
		return false
	}
	p, ok := playerByIDValue(state, actor)
	if !ok || p.Controller != ControllerHuman {
		return false
	}
	return nativeReplayComponent(state, actor) != nil
}
func nativeReplayComponent(state State, actor string) []string {
	for _, component := range state.Policy.Components {
		if slices.Contains(component, actor) {
			return component
		}
	}
	return nil
}
func validateNativePlanningTarget(state State, entry turns.Command) error {
	if state.Phase.Mode == turns.ModeHybrid && entry.Hostile && !slices.Contains(nativeReplayComponent(state, entry.ActorID), entry.TargetPlayerID) {
		return &turns.Error{StatusCode: 422, Message: "hostile action crosses conflict components"}
	}
	return nil
}
func applyNativePlanningConflictHuman(state State, command Command, runtime *rules.RuntimeRules, sources Sources) (State, []Event, Result, error) {
	switch command.Type {
	case CommandNoop, CommandRoundComplete, CommandTakeoverAI, CommandLeaveGame, CommandEndGame:
		return State{}, nil, Result{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	actor := command.ActorPlayerID
	if command.Type == CommandPass {
		next := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex+1]
		if err := runNativeSourceEndHandoff(sources.context, &state, actor, next, state.Phase.Turn, runtime, sources); err != nil {
			return State{}, nil, Result{}, err
		}
		battles, err := advanceNativePlanningHumans(&state, runtime, sources)
		if err != nil {
			return State{}, nil, Result{}, err
		}
		return finalizeNativePlanningReplay(state, command, EventNativeActorEnded, battles, sources)
	}
	sources.nativeSourceSession = &nativeSourceResolutionSession{ctx: sources.context, state: &state, actor: actor, runtime: runtime, sources: sources, purpose: nativeParticipantExecute, command: &command}
	return applyNativeReplayBody(state, command, runtime, sources)
}
func applyNativeReplayBody(state State, command Command, runtime *rules.RuntimeRules, sources Sources) (State, []Event, Result, error) {
	entry, err := ordinaryPolicyEnvelope(state, command, runtime, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if err := validateNativePlanningTarget(state, entry); err != nil {
		return State{}, nil, Result{}, err
	}

	kind, payload, combat, err := applyValidatedMutation(&state, command, runtime, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if err := scheduleNativeDiplomaticNuclearIntents(&state, command.ActorPlayerID, runtime, sources); err != nil {
		return State{}, nil, Result{}, err
	}
	return finalizeApply(state, command, kind, payload, combat, sources)
}

func nextNativePlanningHuman(state State) string {
	for _, id := range state.Phase.ActivePlayerOrder {
		p, ok := playerByIDValue(state, id)
		if ok && p.Controller == ControllerHuman && !slices.Contains(state.Policy.EarlyEnds, id) {
			return id
		}
	}
	return ""
}

// The resolver's one-second clock is not a human planning window. Keep the
// persisted instant when ownership moves to the next unclosed human.
func refreshNativePlanningDeadline(state *State, now time.Time) {
	actor := nextNativePlanningHuman(*state)
	if actor == "" {
		return
	}
	at := now.UTC().Add(24 * time.Hour).Unix()
	if d := state.Policy.Deadline; d != nil {
		at = d.AtUnix
	}
	state.Policy.Deadline = &TurnPolicyDeadline{PlanningTurn: state.Phase.Turn, PlayerID: actor, AtUnix: at}
}
