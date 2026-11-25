package engine

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeSourceMatchedFounding struct {
	ClearCallback *NativeSourceCallbackReference `json:"clear_callback,omitempty"`
	OrderCallback *NativeSourceCallbackReference `json:"order_callback,omitempty"`
	TaskID        string                         `json:"task_id"`
	CommandID     string                         `json:"command_id"`
	Payload       FoundCityPayload               `json:"payload"`
	ArmyID        string                         `json:"army_id"`
	ClearSerial   uint64                         `json:"clear_serial"`
	OrderSerial   uint64                         `json:"order_serial"`
	ClearConsumed bool                           `json:"clear_consumed"`
	OrderConsumed bool                           `json:"order_consumed"`
}

func (p *NativeSourceMatchedFounding) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceMatchedFounding
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceMatchedFounding(next)
	return nil
}

// Private actual command-to-handler continuation. No JSON/data receipt can
// construct it; the normal engine mutation installs it only after the locked
// source factory independently accepted the exact original command/work CAS.
type nativeSourceMatchedBody struct {
	ref     NativeSourceCallbackReference
	taskID  string
	payload FoundCityPayload // frozen from sealed engine request, not caller bytes
}

func nativeSourceMatchedFoundingAdmission(state State, command Command, r *rules.RuntimeRules, sources Sources) (bool, error) {
	a := sources.nativeParticipantProgress
	if a == nil || !a.callbackBody || a.origin == nil || a.origin.scope.SourceCallback == nil || a.origin.scope.SourceCallback.Callback != NativeSourceCallbackMatchResources {
		return false, nil
	}
	if a.disposition != NativeParticipantPolicyProposeBody || a.origin.purpose != nativeParticipantExecute || a.proposal == nil || !reflect.DeepEqual(*a.proposal, command) || command.Type != CommandFoundCity || sources.nativeSourceSession == nil || sources.nativeSourceSession.command == nil || sources.nativeSourceSession.command.ID != command.ID {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(state, *a.origin.scope.SourceCallback, NativeSourceCallbackMatchResources, command.ActorPlayerID); err != nil {
		return false, err
	}
	player, _ := playerByIDValue(state, command.ActorPlayerID)
	work := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if work == nil || work.Matching == nil || work.Matching.Founding != nil || work.Matching.Callback != *a.origin.scope.SourceCallback {
		return false, ErrNativeSourceFrameUnavailable
	}
	schedule, err := nativeSourceMatchingSchedule(context.Background(), state, command.ActorPlayerID, work.Matching, r)
	if err != nil {
		return false, err
	}
	task := schedule.Checkpoint().Pending
	var p FoundCityPayload
	if err := decodePayload(command.Payload, &p); err != nil {
		return false, err
	}
	selected, err := OwnNativeSourceMatchingTask(state, command.ActorPlayerID)
	if err != nil {
		return false, err
	}
	if selected == nil || selected.OrderID != "ORDER_SETTLE" || selected.SupportAction != nil || selected.UnitID != p.UnitID || task == nil || task.Complete || !task.Satisfied || !task.CanExecute || len(task.AgentIDs) != 1 {
		return false, ErrNativeSourceFrameUnavailable
	}
	army, known := armyByID(&state, task.AgentIDs[0])
	if !known || army.OwnerID != command.ActorPlayerID || len(army.UnitIDs) != 1 || army.UnitIDs[0] != p.UnitID || p.CityID != "native-city-"+task.ID || p.Name != defaultCityName(state, command.ActorPlayerID, r) {
		return false, ErrNativeSourceFrameUnavailable
	}
	return true, nil
}

func applyNativeSourceMatchedFounding(state *State, command Command, r *rules.RuntimeRules, sources Sources) error {
	matched, err := nativeSourceMatchedFoundingAdmission(*state, command, r, sources)
	if err != nil {
		return err
	}
	if !matched {
		return ErrNativeSourceFrameUnavailable
	}
	bound := *sources.nativeSourceSession
	bound.state, bound.runtime, bound.sources = state, r, sources
	ref := *sources.nativeParticipantProgress.origin.scope.SourceCallback
	player, _ := playerByIDValue(*state, command.ActorPlayerID)
	schedule, err := nativeSourceMatchingSchedule(bound.ctx, *state, command.ActorPlayerID, state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work.Matching, r)
	if err != nil {
		return err
	}
	var payload FoundCityPayload
	if err := decodePayload(sources.nativeParticipantProgress.origin.scope.Command.Payload, &payload); err != nil {
		return err
	}
	bound.matchedBody = &nativeSourceMatchedBody{ref: ref, taskID: schedule.Checkpoint().Pending.ID, payload: payload}
	admitted, err := bound.runInline()
	if err != nil {
		return err
	}
	if admitted != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) runNativeSourceMatchedFoundingTask() error {
	if !s.processing || s.matchedBody == nil || s.command == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return err
	}
	if ref != s.matchedBody.ref {
		return ErrNativeSourceFrameUnavailable
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	work := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	schedule, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, work.Matching, s.runtime)
	if err != nil {
		return err
	}
	task := schedule.Checkpoint().Pending
	if task == nil || task.ID != s.matchedBody.taskID || len(task.AgentIDs) != 1 || work.Matching.Founding != nil {
		return ErrNativeSourceFrameUnavailable
	}
	payload := s.matchedBody.payload
	if !nativeSourceScriptsExcludeEvent(s.runtime, "ClearOrders") || !nativeSourceScriptsExcludeEvent(s.runtime, "SettleOrder") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	w := trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	pendingQueue := len(trial.state.NativeSourceTurn.Events.Queue)
	serial := trial.state.NativeSourceTurn.Events.NextSerial
	// ArmyData::PerformOrderHere8354–8457 first inserts the mapped order, then
	// ClearOrders AFTER_CURRENT. Therefore Clear executes first. No fake path,
	// MoveOrder or eager Settle event is emitted for this actual zero-step path.
	w.Matching.Founding = &NativeSourceMatchedFounding{TaskID: task.ID, CommandID: s.command.ID, Payload: payload, ArmyID: task.AgentIDs[0], OrderSerial: serial, ClearSerial: serial + 1}
	if err := trial.insertBatch(nativeSourceAfterCurrent, []NativeSourceEvent{{Kind: NativeSourceEventSettleOrder, Actor: s.actor, SubjectID: task.AgentIDs[0]}, {Kind: NativeSourceEventClearOrders, Actor: s.actor, SubjectID: task.AgentIDs[0]}}); err != nil {
		return err
	}
	w = trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work // insertion owns a fresh frontier/scheduler
	// GotoGoalTaskSolution marks the actual agent nonexecutable; Execute_Task
	// returns IN_PROGRESS while the child orders have not run. Exec quota is not
	// invented: the released m_exec_goal_count has no writer in this source body.
	beforeResolve := schedule.Checkpoint()
	terminal, witness, err := resolveNativeSourceMatchingNoActionTail(s.ctx, schedule, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: task.AgentIDs[0], Executable: false}}}, ref)
	if err != nil {
		slot := &trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
		if err := trial.stageNativeSourcePairedMatch(ref, slot.Work, slot.Goals, schedule, pendingQueue); err != nil {
			return err
		}
		if err := check(); err != nil {
			return err
		}
		*s.state = *trial.state
		return nil
	}
	w = trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if err := installNativeSourceMatchingNoActionResult(w, beforeResolve, terminal, witness); err != nil {
		return err
	}
	markNativeSourceSquadExecuted(w, task.AgentIDs[0])
	cycles, err := nativeSourceMatchingCycles(s.runtime)
	if err != nil {
		return err
	}
	if ref.MatchCycle+1 >= cycles {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventProcessMatches, Actor: s.actor, MatchCycle: ref.MatchCycle + 1}); err != nil {
		return err
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func validateNativeSourceMatchedFoundingRecord(state State, actor string, pass *NativeSourceMatchingPass, cp retail.ScheduleCheckpoint) error {
	p := pass.Founding
	if p == nil {
		if pass.NoActionTail != nil || cp.Done || cp.Pending == nil || cp.Serial != 1 || cp.LastReceipt != nil {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	if err := validateNativeSourceMatchedFoundingOrders(state, actor, pass); err != nil {
		return err
	}
	if cp.Pending != nil || !cp.Done || cp.LastReceipt == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if pass.NoActionTail != nil {
		if err := replayNativeSourceMatchingNoActionTail(context.Background(), pass.NoActionTail, pass.Callback, cp, p.TaskID, p.ArmyID); err != nil {
			return err
		}
		before, err := retail.DecodeSchedule(context.Background(), pass.NoActionTail.BeforeCheckpoint, pass.NoActionTail.BeforeDigest, cp.Identity)
		if err != nil || !before.Checkpoint().Pending.Satisfied {
			return ErrNativeSourceFrameUnavailable
		}
	} else if cp.Serial != 1 || cp.LastReceipt.TaskID != p.TaskID || len(cp.Allocation.Committed) != 1 || cp.Allocation.Committed[0].AgentID != p.ArmyID {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func validateNativeSourceMatchedFoundingOrders(state State, actor string, pass *NativeSourceMatchingPass) error {
	p := pass.Founding
	if p == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if !physicalBodyToken(p.TaskID) || !physicalBodyToken(p.CommandID) || !physicalBodyToken(p.ArmyID) || !physicalBodyToken(p.Payload.UnitID) || p.Payload.CityID != "native-city-"+p.TaskID || p.ClearSerial != p.OrderSerial+1 || p.OrderSerial <= pass.Callback.EventSerial || p.ClearSerial >= state.NativeSourceTurn.Events.NextSerial || p.ClearConsumed != (p.ClearCallback != nil) || p.OrderConsumed != (p.OrderCallback != nil) || p.OrderConsumed && !p.ClearConsumed {
		return ErrNativeSourceFrameUnavailable
	}
	if name, err := normalizedCityName(p.Payload.Name); err != nil || name != p.Payload.Name {
		return ErrNativeSourceFrameUnavailable
	}
	for _, entry := range []struct {
		ref      *NativeSourceCallbackReference
		kind     NativeSourceEventKind
		callback NativeSourceCallbackKind
		serial   uint64
	}{{p.ClearCallback, NativeSourceEventClearOrders, NativeSourceCallbackClearOrders, p.ClearSerial}, {p.OrderCallback, NativeSourceEventSettleOrder, NativeSourceCallbackSettleOrder, p.OrderSerial}} {
		if entry.ref == nil {
			continue
		}
		ref := *entry.ref
		if ref.Version != pass.Callback.Version || ref.RulesHash != pass.Callback.RulesHash || ref.ProgramHash != pass.Callback.ProgramHash || ref.NativeIdentityHash != pass.Callback.NativeIdentityHash || ref.Actor != actor || ref.EventActor != actor || ref.FrameTurn != pass.Callback.FrameTurn || ref.PlayerRound != pass.Callback.PlayerRound || ref.ParticipantInvocation != pass.Callback.ParticipantInvocation || ref.FrameStage != NativeSourceStageCallback || ref.EventKind != entry.kind || ref.Callback != entry.callback || ref.CallbackOrdinal != 0 || ref.EventSerial != entry.serial || ref.SubjectID != p.ArmyID || ref.MatchCycle != 0 || ref.FrameGeneration <= pass.Callback.FrameGeneration || ref.FrameGeneration > state.NativeSourceTurn.Generation {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if p.OrderCallback != nil && p.OrderCallback.FrameGeneration <= p.ClearCallback.FrameGeneration {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func nativeSourceMatchedOrderBinding(state State, event NativeSourceEvent) (*NativeSourceMatchedFounding, error) {
	player, known := playerByIDValue(state, event.Actor)
	if !known || player.NativeIndex == nil || state.NativeSourceTurn.Scheduler == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	w := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if w == nil || w.Matching == nil || w.Matching.Founding == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	p := w.Matching.Founding
	if p.ArmyID != event.SubjectID || event.Turn != w.Matching.Callback.FrameTurn || event.PlayerRound != w.Matching.Callback.PlayerRound {
		return nil, ErrNativeSourceFrameUnavailable
	}
	switch event.Kind {
	case NativeSourceEventClearOrders:
		if event.Serial != p.ClearSerial || p.ClearConsumed || p.OrderConsumed {
			return nil, ErrNativeSourceFrameUnavailable
		}
	case NativeSourceEventSettleOrder:
		if event.Serial != p.OrderSerial || !p.ClearConsumed || p.OrderConsumed {
			return nil, ErrNativeSourceFrameUnavailable
		}
	default:
		return nil, ErrNativeSourceFrameUnavailable
	}
	return p, nil
}
func (s *nativeSourceResolutionSession) runNativeSourceMatchedOrder() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil || s.matchedFoundingCommandID() == "" {
		return ErrNativeSourceFrameUnavailable
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	p, err := nativeSourceMatchedOrderBinding(*trial.state, e)
	if err != nil {
		return err
	}
	if p.CommandID != s.matchedFoundingCommandID() {
		return ErrNativeSourceFrameUnavailable
	}
	a, known := armyByID(trial.state, p.ArmyID)
	if !known || !nativeArmyOrdersKnownEmpty(*a) || a.NativeBegin == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	expected := NativeSourceCallbackClearOrders
	if e.Kind == NativeSourceEventSettleOrder {
		expected = NativeSourceCallbackSettleOrder
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, expected)
	if err != nil {
		return err
	}
	if e.Kind == NativeSourceEventClearOrders {
		p.ClearCallback = &ref
		p.ClearConsumed = true
	} else {
		if a.NativeBegin.ExecutedThisTurn {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		// AddOrders(SETTLE)->ExecuteOrders installs and consumes the order in this
		// same non-yielding PRIMARY, sets Executed and emits the real Settle child.
		a.NativeBegin.ExecutedThisTurn = true
		p.OrderCallback = &ref
		p.OrderConsumed = true
		if err := queueNativeSourceMatchedSettle(trial, p); err != nil {
			return err
		}
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func queueNativeSourceMatchedSettle(s *nativeSourceResolutionSession, p *NativeSourceMatchedFounding) error {
	if !s.processing || s.matchedFoundingCommandID() != p.CommandID || s.state.NativeSourceTurn.Events.Current == nil || s.state.NativeSourceTurn.Events.Current.Kind != NativeSourceEventSettleOrder {
		return ErrNativeSourceFrameUnavailable
	}
	if old := s.state.NativeSourceTurn.Events.Founding; old != nil && !old.Killed {
		return ErrNativeSourceFrameUnavailable
	}
	unit, known := unitByID(*s.state, p.Payload.UnitID)
	if !known || unit.ArmyID != p.ArmyID || unit.OwnerID != s.actor {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	if !nativeSourceScriptsExcludeEvent(s.runtime, "Settle") || !nativeSourceScriptsExcludeEvent(s.runtime, "CreateCity") || !nativeSourceScriptsExcludeEvent(s.runtime, "KillUnit") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	s.state.NativeSourceTurn.Events.Founding = &NativeSourceFounding{Actor: s.actor, RulesHash: s.state.Rules.ContentHash, CommandID: p.CommandID, Generation: s.state.NativeSourceTurn.Generation, Turn: s.state.Phase.Turn, PlayerRound: *cursor.SourceRound, Payload: p.Payload, FounderTypeID: unit.TypeID, ArmyID: unit.ArmyID, TileID: unit.TileID, SettleSerial: s.state.NativeSourceTurn.Events.NextSerial}
	return s.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventSettle, Actor: s.actor, SubjectID: unit.ArmyID})
}

// Historical completion DATA, not command/callback authority. Its live use is
// still guarded by the owning source handler and independently validated work.
func nativeSourceMatchingFounded(state State, actor string, work *NativeSourceSchedulerWork) bool {
	return nativeSourceFoundingPass(state, actor, work) != nil
}

func finishNativeSourceMatchedFoundingBody(state State, admitted *NativeParticipantProgressAdmission, eventType string) error {
	if admitted == nil || admitted.origin == nil || admitted.origin.scope.SourceCallback == nil {
		return ErrNativeSourceFrameUnavailable
	}
	p := state.NativeSourceTurn.Events.Founding
	scope := admitted.origin.scope
	if eventType != "city.founded" || p == nil || !p.Killed || p.Created == nil || p.CommandID != scope.Command.ID || p.Actor != scope.Cursor.PlayerID || len(state.NativeSourceTurn.Events.Queue) != 0 {
		return fmt.Errorf("native matched founding has no completed actual source outcome")
	}
	if current := state.NativeSourceTurn.Events.Current; current != nil {
		if state.NativeSourceTurn.Stage != NativeSourceStageCallback || current.Kind != NativeSourceEventEndTurn || current.Callback != NativeSourceCallbackPlayerEnd || current.Actor != scope.Cursor.PlayerID || current.CallbackFrameGeneration <= p.Created.FrameGeneration {
			return ErrNativeSourceFrameUnavailable
		}
		runtime, err := runtimeRulesForState(state)
		if err != nil {
			return err
		}
		ref, err := CurrentNativeSourceCallbackReference(state, scope.Cursor.PlayerID, NativeSourceCallbackPlayerEnd)
		if err != nil {
			return err
		}
		return nativeSourceDirectorEndBody(state, ref, runtime)
	}
	if state.NativeSourceTurn.Stage != NativeSourceStageDispatch {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
