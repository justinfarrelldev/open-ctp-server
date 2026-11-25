package engine

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// An actual zero-step ORDER_MOVE has EventName "" and no remaining path moves.
// ArmyData::PerformOrderHere therefore emits ONLY ClearOrders AFTER_CURRENT.
// The goal returns IN_PROGRESS and marks its agent nonexecutable BEFORE that
// child executes. No movement, debit, fortification or ordinary body is invented.
type NativeSourceMatchedClear struct {
	BeforeCheckpoint []byte                         `json:"before_checkpoint"`
	BeforeDigest     string                         `json:"before_digest"`
	TaskID           string                         `json:"task_id"`
	GoalID           string                         `json:"goal_id"`
	ArmyID           string                         `json:"army_id"`
	CityID           string                         `json:"city_id"`
	ClearSerial      uint64                         `json:"clear_serial"`
	ClearCallback    *NativeSourceCallbackReference `json:"clear_callback,omitempty"`
}

func (p *NativeSourceMatchedClear) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceMatchedClear
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceMatchedClear(next)
	return nil
}

func (s *nativeSourceResolutionSession) runNativeSourceClearOnlyTask() (bool, error) {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return false, err
	}
	handled, err := trial.runNativeSourceClearOnlyTaskInTrial()
	if err != nil {
		return false, err
	}
	if err = unchanged(); err != nil {
		return false, err
	}
	if handled {
		*s.state = *trial.state
		s.clearOnlyPrepared, s.clearOnlyTask = trial.clearOnlyPrepared, trial.clearOnlyTask
	}
	return handled, nil
}

func (s *nativeSourceResolutionSession) runNativeSourceClearOnlyTaskInTrial() (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	if !s.processing {
		return false, ErrNativeSourceFrameUnavailable
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	w := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if w == nil || w.Matching == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	// A batch offers only remote approaches. Its zero-step city order cannot
	// fall through as a move or be consumed by the dedicated clear writer.
	if w.Matching.Batch != nil {
		return false, nil
	}
	schedule, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, w.Matching, s.runtime)
	if err != nil {
		return false, err
	}
	task := schedule.Checkpoint().Pending
	if task == nil || len(task.AgentIDs) != 1 || !task.CanExecute {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	var selected *NativeSourceGoal
	for n := range s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals {
		g := &s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals[n]
		if nativeSourceGoalAllocationID(*g) == task.GoalID {
			selected = g
			break
		}
	}
	if selected == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	if selected.Evaluation == nil || selected.Evaluation.City == nil {
		return false, nil
	}
	if s.clearOnlyPrepared != task.ID {
		return false, ErrNativeSourceFrameUnavailable
	}
	army, known := armyByID(s.state, task.AgentIDs[0])
	city, exists := cityByID(*s.state, selected.TargetCityID)
	if !known || !exists || army.OwnerID != s.actor || city.OwnerID != s.actor || len(army.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*army) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	unit, known := unitByID(*s.state, army.UnitIDs[0])
	if !known || unit.TransportID != "" || unit.InSpace {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if unit.TileID != city.TileID {
		return false, nil
	} // remote garrisons take a normal matched move
	if !nativeSourceScriptsExcludeEvent(s.runtime, "ClearOrders") {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return false, err
	}
	// The outer handler already owns world/rules and checks original roots.
	trial := s
	w = trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	w.Matching.ClearOnly = &NativeSourceMatchedClear{BeforeCheckpoint: append([]byte(nil), w.Matching.Checkpoint...), BeforeDigest: w.Matching.Digest, TaskID: task.ID, GoalID: task.GoalID, ArmyID: army.ID, CityID: city.ID, ClearSerial: trial.state.NativeSourceTurn.Events.NextSerial}
	trial.clearOnlyTask = task.ID
	if err = trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventClearOrders, Actor: s.actor, SubjectID: army.ID}); err != nil {
		return false, err
	}
	beforeResolve := schedule.Checkpoint()
	schedule, witness, err := resolveNativeSourceMatchingNoActionTail(s.ctx, schedule, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: army.ID, Executable: false}}}, ref)
	if err != nil {
		return false, err
	}
	w = trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if err := installNativeSourceMatchingNoActionResult(w, beforeResolve, schedule, witness); err != nil {
		return false, err
	}
	for i := range w.Squads {
		for j := range w.Squads[i].Agents {
			if w.Squads[i].Agents[j].ID == army.ID {
				w.Squads[i].Agents[j].Executable = false
			}
		}
	}
	if err = trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventProcessMatches, Actor: s.actor, MatchCycle: ref.MatchCycle + 1}); err != nil {
		return false, err
	}
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return false, err
	}
	s.clearOnlyPrepared = ""
	return true, nil
}

func nativeSourceMatchedClearBinding(state State, e NativeSourceEvent) (*NativeSourceMatchedClear, error) {
	player, known := playerByIDValue(state, e.Actor)
	if !known || player.NativeIndex == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil || e.Kind != NativeSourceEventClearOrders {
		return nil, ErrNativeSourceFrameUnavailable
	}
	w := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if w == nil || w.Matching == nil || w.Matching.ClearOnly == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	p := w.Matching.ClearOnly
	if e.Serial != p.ClearSerial || e.SubjectID != p.ArmyID || e.Turn != w.Matching.Callback.FrameTurn || e.PlayerRound != w.Matching.Callback.PlayerRound || p.ClearCallback != nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return p, nil
}

func (s *nativeSourceResolutionSession) runNativeSourceMatchedClear() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || s.clearOnlyTask == "" || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	p, err := nativeSourceMatchedClearBinding(*trial.state, e)
	if err != nil {
		return err
	}
	if p.TaskID != s.clearOnlyTask {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackClearOrders)
	if err != nil {
		return err
	}
	if err = ValidateNativeSourceCallbackReference(*trial.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	army, known := armyByID(trial.state, p.ArmyID)
	if !known || army.OwnerID != s.actor || !nativeArmyOrdersKnownEmpty(*army) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// The actual ClearOrders handler sees a known empty queue: no fake move,
	// Executed flag, movement0 or order is assigned. It still consumes its GEV.
	copy := ref
	p.ClearCallback = &copy
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	s.clearOnlyTask = ""
	return nil
}

func validateNativeSourceMatchedClearRecord(state State, actor string, pass *NativeSourceMatchingPass, cp retail.ScheduleCheckpoint) error {
	p := pass.ClearOnly
	if p == nil || pass.Founding != nil || !physicalBodyToken(p.TaskID) || !physicalBodyToken(p.GoalID) || !physicalBodyToken(p.ArmyID) || !physicalBodyToken(p.CityID) || p.ClearSerial <= pass.Callback.EventSerial || p.ClearSerial >= state.NativeSourceTurn.Events.NextSerial || cp.Pending != nil || !cp.Done || cp.LastReceipt == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if p.ClearCallback != nil {
		ref := *p.ClearCallback
		if ref.Version != rules.NativeSourceEventsVersion || ref.Actor != actor || ref.EventActor != actor || ref.SubjectID != p.ArmyID || ref.EventKind != NativeSourceEventClearOrders || ref.Callback != NativeSourceCallbackClearOrders || ref.CallbackOrdinal != 0 || ref.MatchCycle != 0 || ref.EventSerial != p.ClearSerial || ref.FrameTurn != pass.Callback.FrameTurn || ref.PlayerRound != pass.Callback.PlayerRound || ref.ParticipantInvocation != pass.Callback.ParticipantInvocation || ref.RulesHash != pass.Callback.RulesHash || ref.ProgramHash != pass.Callback.ProgramHash || ref.NativeIdentityHash != pass.Callback.NativeIdentityHash || ref.FrameStage != NativeSourceStageCallback || ref.FrameGeneration <= pass.Callback.FrameGeneration || ref.FrameGeneration > state.NativeSourceTurn.Generation {
			return ErrNativeSourceFrameUnavailable
		}
	}
	// Replay the pure schedule transition, not the world or the callback. This
	// proves the exact IN_PROGRESS/nonexecutable result instead of trusting a
	// serialized receipt as an outcome writer.
	schedule, err := retail.DecodeSchedule(context.Background(), p.BeforeCheckpoint, p.BeforeDigest, cp.Identity)
	if err != nil {
		return err
	}
	before := schedule.Checkpoint()
	task := before.Pending
	if before.Done || before.Serial != 1 || before.LastReceipt != nil || task == nil || task.ID != p.TaskID || task.GoalID != p.GoalID || len(task.AgentIDs) != 1 || task.AgentIDs[0] != p.ArmyID || !task.CanExecute {
		return ErrNativeSourceFrameUnavailable
	}
	if pass.NoActionTail != nil {
		if !reflect.DeepEqual(p.BeforeCheckpoint, pass.NoActionTail.BeforeCheckpoint) || p.BeforeDigest != pass.NoActionTail.BeforeDigest {
			return ErrNativeSourceFrameUnavailable
		}
		if err := replayNativeSourceMatchingNoActionTail(context.Background(), pass.NoActionTail, pass.Callback, cp, p.TaskID, p.ArmyID); err != nil {
			return err
		}
	} else {
		schedule, err = schedule.Resolve(context.Background(), retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: p.ArmyID, Executable: false}}})
		if err != nil {
			return err
		}
		schedule, next, err := schedule.Next(context.Background())
		if err != nil {
			return err
		}
		if next != nil || !reflect.DeepEqual(schedule.Checkpoint(), cp) {
			return ErrNativeSourceFrameUnavailable
		}
	}
	found := false
	for _, g := range cp.Input.Goals {
		if g.ID == p.GoalID {
			found = true
		}
	}
	if !found || pass.NoActionTail == nil && (len(cp.Allocation.Committed) != 1 || cp.Allocation.Committed[0].AgentID != p.ArmyID) {
		return fmt.Errorf("source clear-only task lost actual goal/agent commitment")
	}
	return nil
}

// Later matching cycles may retain this same pass only while its sole live
// agent is genuinely nonexecutable and its completed clear callback precedes
// the current callback in the SAME owner invocation. No usable resource remains
// to transfer to another goal. This never resets a new owner's/round's work.
func nativeSourceClearOnlyCycles(state State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	if w == nil || w.Matching == nil || w.Matching.ClearOnly == nil || w.Matching.ClearOnly.ClearCallback == nil || len(w.NewSquads) != 0 || len(w.Squads) != 1 || len(w.Squads[0].Agents) != 1 || len(w.Matches) == 0 || w.CommittedAgents != 1 || w.TotalAgents != 1 {
		return false
	}
	p := w.Matching.ClearOnly
	// Matches are candidate goal/squad pairs, NOT a census of resources or
	// commitments. Several lower-ranked candidates may name this same army.
	for _, plan := range w.Matches {
		if plan.SquadID != p.ArmyID {
			return false
		}
	}
	a := w.Squads[0].Agents[0]
	base := w.Matching.Callback
	if a.ID != p.ArmyID || w.Squads[0].ID != p.ArmyID || a.Dead || a.Executable || ref.Actor != actor || ref.EventActor != actor || ref.EventKind != NativeSourceEventProcessMatches || (ref.Callback != NativeSourceCallbackProcessSquadChanges && ref.Callback != NativeSourceCallbackMatchResources) || ref.NativeIdentityHash != base.NativeIdentityHash || ref.RulesHash != base.RulesHash || ref.ProgramHash != base.ProgramHash || ref.PlayerRound != base.PlayerRound || ref.ParticipantInvocation != base.ParticipantInvocation || ref.FrameTurn != base.FrameTurn || ref.MatchCycle <= base.MatchCycle || ref.FrameGeneration <= p.ClearCallback.FrameGeneration {
		return false
	}
	army, known := armyByID(&state, p.ArmyID)
	return known && army.OwnerID == actor && nativeArmyOrdersKnownEmpty(*army)
}
