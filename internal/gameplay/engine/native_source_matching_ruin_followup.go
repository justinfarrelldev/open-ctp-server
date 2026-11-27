package engine

import (
	"bytes"
	"context"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Historical join of a new squad's actual class, the prior moved pass and the
// ordered bids attempted at the later squad callback. It is not body authority.
type NativeSourceRuinFollowup struct {
	PreviousDigest string                        `json:"previous_digest"`
	ClassCallback  NativeSourceCallbackReference `json:"class_callback"`
	ClassInput     NativeSourceArmyClassInput    `json:"class_input"`
	Bids           []retail.AllocationBid        `json:"bids"`
	Strength       retail.AllocationStrength     `json:"strength"`
}

func (p *NativeSourceRuinFollowup) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceRuinFollowup
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceRuinFollowup(next)
	return nil
}

func cloneNativeSourceRuinFollowup(p *NativeSourceRuinFollowup) *NativeSourceRuinFollowup {
	if p == nil {
		return nil
	}
	next := *p
	next.ClassInput.TypeIDs = slices.Clone(p.ClassInput.TypeIDs)
	next.Bids = slices.Clone(p.Bids)
	return &next
}

func nativeSourceRuinFollowupBirth(w *NativeSourceSchedulerWork, prior *NativeSourceMatchingPass) *NativeSourceSquadBirth {
	if w == nil || prior == nil || prior.Move == nil || prior.RuinFollowup != nil || prior.Human || prior.SelectionBounds != nil || !prior.Move.Complete || len(prior.Move.Steps) != 4 || len(w.SquadBirths) != 2 {
		return nil
	}
	birth := &w.SquadBirths[1]
	if birth.RuinMove == nil || *birth.RuinMove != prior.Move.Steps[2] || birth.Callback == nil || birth.Callback.FrameGeneration <= prior.Move.Steps[3].FrameGeneration {
		return nil
	}
	return birth
}

func nativeSourceRuinFollowupCycle(previous, current NativeSourceCallbackReference, birth *NativeSourceSquadBirth) bool {
	if birth == nil || birth.Callback == nil || current.MatchCycle != previous.MatchCycle+2 || current.FrameGeneration <= birth.Callback.FrameGeneration || current.EventSerial <= birth.Callback.EventSerial {
		return false
	}
	previous.MatchCycle, previous.EventSerial, previous.FrameGeneration = current.MatchCycle, current.EventSerial, current.FrameGeneration
	previous.Callback, previous.CallbackOrdinal = current.Callback, current.CallbackOrdinal
	return previous == current
}

func nativeSourceRuinFollowupPending(ctx context.Context, previous *retail.Schedule, identity retail.ScheduleIdentity, squad retail.AllocationSquad, p *NativeSourceRuinFollowup) (*retail.Schedule, error) {
	cp := previous.Checkpoint()
	if !cp.Done || len(cp.Input.Squads) != 1 || len(cp.Input.Squads[0].Agents) != 1 || len(cp.Allocation.Committed) != 1 || cp.Allocation.ReleasedGoalID != "" || cp.Allocation.HighestUndercommitted != retail.BadUtility {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	mover := cp.Input.Squads[0].Agents[0]
	if mover.Dead || mover.Executable || mover.ID != cp.Allocation.Committed[0].AgentID {
		return nil, ErrNativeSourceFrameUnavailable
	}
	next, err := retail.ResumeRetainedCycleWithNewSquad(ctx, previous, identity, squad, p.Bids, p.Strength)
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(next.Checkpoint().Allocation.Plans); i++ {
		var task *retail.ExecutionTask
		next, task, err = next.Next(ctx)
		if err != nil {
			return nil, err
		}
		if task == nil || task.Complete {
			break
		}
		if task.CanExecute {
			if task.Satisfied && len(task.AgentIDs) == 1 && task.AgentIDs[0] == squad.ID && task.GoalID != cp.Allocation.Committed[0].GoalID {
				return next, nil
			}
			break
		}
		// CTPGoal::Execute_Task's literal ALREADY_MOVED early return; all
		// committed agents of this task have their real previous flags.
		next, err = next.Resolve(ctx, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskAlreadyMoved})
		if err != nil {
			return nil, err
		}
	}
	return nil, ErrNativeSourceTurnCallbacksUnavailable
}

func (s *nativeSourceResolutionSession) prepareNativeSourceRuinFollowup(slot NativeSourceSchedulerSlot, ref NativeSourceCallbackReference) (bool, error) {
	w := slot.Work
	prior := w.Matching
	birth := nativeSourceRuinFollowupBirth(w, prior)
	if birth == nil || !nativeSourceRuinFollowupCycle(prior.Callback, ref, birth) || w.Sort != nil || len(w.NewSquads) != 0 || len(w.Squads) != 2 || w.TotalAgents != 2 || w.Classes == nil || len(w.Classes.Armies) != 2 || !nativeSourceRetainedRemovalReference(w.Classes.Callback, ref) || w.Classes.Armies[1].ArmyID != birth.ArmyID || len(w.MatchingHistory) >= maxNativeSourceGoals {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	previous, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, prior, s.runtime)
	if err != nil {
		return false, err
	}
	cp := previous.Checkpoint()
	if len(cp.Input.Squads) != 1 || !reflect.DeepEqual(cp.Allocation.Plans, w.Matches) || len(cp.Allocation.Committed) != int(w.CommittedAgents) || len(cp.Allocation.Committed) != 1 {
		return false, ErrNativeSourceFrameUnavailable
	}
	oldSquad := cp.Input.Squads[0]
	if len(oldSquad.Agents) != 1 || oldSquad.Agents[0].Executable || oldSquad.Agents[0].ID != prior.Move.ArmyID {
		return false, ErrNativeSourceFrameUnavailable
	}
	for _, write := range cp.Allocation.StrengthWrites {
		oldSquad.Agents[0].Strength = write.After
	}
	if !reflect.DeepEqual(oldSquad, w.Squads[0]) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return false, err
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil || cursor == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return false, err
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(s.ctx, program, goalpolicy.OrderPin{ContentHash: s.state.Rules.ContentHash, OrderSchemaVersion: s.runtime.OrderSchemaVersion, OrderSourceSHA256: s.runtime.OrderSourceSHA256, Orders: s.runtime.Orders})
	if err != nil {
		return false, err
	}
	squad := w.Squads[1]
	if squad.ID != birth.ArmyID || len(squad.Agents) != 1 {
		return false, ErrNativeSourceFrameUnavailable
	}
	class := squad.Agents[0].Class
	goals := make(map[string]NativeSourceGoal, len(slot.Goals))
	for _, g := range slot.Goals {
		policy, known := policies.Goal(g.TypeID)
		if !known || nativeSourceUnrankedGoal(g) && policy.RequiredClass&class == policy.RequiredClass {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		goals[nativeSourceGoalAllocationID(g)] = g
	}
	// The already committed goal must still be incomplete when the new total
	// allows the scheduler to revisit it (it was not visited in the old pass).
	g := goals[cp.Allocation.Committed[0].GoalID]
	if g.Evaluation == nil || g.Evaluation.Settlement == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	target, known := nativeSourceSettlementPosition(*s.state, g)
	sight := MovementSight(*s.state, s.actor, true)
	if !known || target.OwnerID != "" || !sight[target.ID] || !nativeObservedFoundingSite(*s.state, sight, s.actor, target) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, city := cityByTile(*s.state, target.ID); city {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	proof := &NativeSourceRuinFollowup{PreviousDigest: prior.Digest, ClassCallback: w.Classes.Callback, ClassInput: w.Classes.Armies[1], Bids: []retail.AllocationBid{}}
	blockedType := ""
	for _, old := range retail.RetainedNewSquadGoals(cp, class) {
		if old.TypeID == blockedType {
			continue
		}
		goal, known := goals[old.ID]
		if !known || goal.Evaluation == nil || goal.Evaluation.Settlement == nil || goal.Evaluation.PriorityBounds != nil && goal.Evaluation.SettlementDecision == nil {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		target, known := nativeSourceSettlementPosition(*s.state, goal)
		if !known || target.OwnerID != "" || !sight[target.ID] || !nativeObservedFoundingSite(*s.state, sight, s.actor, target) {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		policy, _ := policies.Goal(goal.TypeID)
		bid, fresh, err := nativeSourceSettlementBid(s.ctx, *s.state, s.actor, goal, squad, policy, strategy, s.runtime)
		if err != nil {
			return false, err
		}
		proof.Bids = append(proof.Bids, bid)
		if bid.Value <= retail.BadUtility {
			blockedType = old.TypeID
		} else if proof.Strength.AgentID != "" && proof.Strength != fresh {
			return false, ErrNativeSourceFrameUnavailable
		} else {
			proof.Strength = fresh
		}
	}
	pending, err := nativeSourceRuinFollowupPending(s.ctx, previous, nativeSourceMatchingIdentity(*s.state, s.actor, ref), squad, proof)
	if err != nil {
		return false, err
	}
	w.MatchingHistory = append(w.MatchingHistory, archiveMatchingWriter(prior))
	w.Matching = &NativeSourceMatchingPass{Callback: ref, RuinFollowup: proof}
	if err := installNativeSourceMatchingNoActionResult(w, cp, pending, nil); err != nil {
		return false, err
	}
	// Only another ordinary settlement approach is joined. Do not publish
	// an unusable pending body or enter a second ruin/registration chain.
	task, err := OwnNativeSourceMatchingTask(*s.state, s.actor)
	if err != nil {
		return false, err
	}
	if task == nil || !task.ApproachSettlement || task.OrderID != "ORDER_MOVE" {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	destination, known := tileByID(*s.state, task.NextTileID)
	if !known || destination.Ruin != nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	_, _, err = resolveNativeSourceMatchedMoveTail(s.ctx, pending, ref, slot.Goals, s.state.NativeSourceTurn.Events.NextSerial+1)
	return err == nil, err
}

func validateNativeSourceRuinFollowup(state State, actor string, w *NativeSourceSchedulerWork, prior, p *NativeSourceMatchingPass, r *rules.RuntimeRules) error {
	proof := p.RuinFollowup
	birth := nativeSourceRuinFollowupBirth(w, prior)
	if proof == nil || birth == nil || p.Human || p.SelectionBounds != nil || p.ClearOnly != nil || p.Founding != nil || p.Completion != nil || proof.PreviousDigest != prior.Digest || proof.ClassInput.ArmyID != birth.ArmyID || len(proof.ClassInput.TypeIDs) != 1 || !nativeSourceRuinFollowupCycle(prior.Callback, p.Callback, birth) || !nativeSourceRetainedRemovalReference(proof.ClassCallback, p.Callback) || proof.ClassCallback.FrameGeneration <= birth.Callback.FrameGeneration {
		return ErrNativeSourceFrameUnavailable
	}
	class, err := nativeSourceRecordedArmyClass(context.Background(), proof.ClassInput, r)
	if err != nil {
		return err
	}
	squad := retail.AllocationSquad{ID: birth.ArmyID, Agents: []retail.AllocationAgent{{ID: birth.ArmyID, Class: class, Executable: true, NeedsOrders: true}}}
	previous, err := nativeSourceMatchingSchedule(context.Background(), state, actor, prior, r)
	if err != nil {
		return err
	}
	pending, err := nativeSourceRuinFollowupPending(context.Background(), previous, nativeSourceMatchingIdentity(state, actor, p.Callback), squad, proof)
	if err != nil {
		return err
	}
	raw, digest, err := retail.EncodeSchedule(pending)
	if err != nil {
		return err
	}
	if p.Move != nil {
		if !bytes.Equal(raw, p.Move.BeforeCheckpoint.bytes()) || digest != p.Move.BeforeDigest {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	// A pending proof may cross a save only at the exact unconsumed source
	// callback. After the body, the Move's before bytes prove this same cursor.
	h := state.NativeSourceTurn
	e := h.Events.Current
	if p != w.Matching || p.NoActionTail != nil || !bytes.Equal(raw, p.Checkpoint.bytes()) || digest != p.Digest ||
		w.Classes == nil || w.Classes.Callback != proof.ClassCallback || len(w.Classes.Armies) != 2 || !reflect.DeepEqual(w.Classes.Armies[1], proof.ClassInput) ||
		e == nil || h.Stage != NativeSourceStageCallback || h.Generation != p.Callback.FrameGeneration || e.CallbackFrameGeneration != h.Generation ||
		e.Serial != p.Callback.EventSerial || e.Callback != p.Callback.Callback || e.Actor != actor || e.MatchCycle != p.Callback.MatchCycle {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func nativeSourceWithoutArmy(roster []string, armyID string) []string {
	retained := make([]string, 0, len(roster))
	for _, id := range roster {
		if id != armyID {
			retained = append(retained, id)
		}
	}
	return retained
}

// Classification only. The next read or submission independently asks the
// original policy factory for this exact active pending body and work CAS.
func nativeSourceRuinPendingAt(w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	return w != nil && w.Matching != nil && w.Matching.RuinFollowup != nil && w.Matching.Move == nil && w.Matching.Callback == ref
}

func finishNativeSourceMoveAtRuinFollowup(state State, scope NativeParticipantProgressRequest) error {
	actor := scope.Cursor.PlayerID
	ref, err := CurrentNativeSourceCallbackReference(state, actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return err
	}
	player, _ := playerByIDValue(state, actor)
	w := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if !nativeSourceRuinPendingAt(w, ref) || len(w.MatchingHistory) == 0 || len(state.NativeSourceTurn.Events.Queue) != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	prior := w.MatchingHistory[len(w.MatchingHistory)-1].borrow()
	if scope.SourceCallback == nil || prior.Callback != *scope.SourceCallback || prior.Move == nil || !prior.Move.Complete || prior.Move.CommandID != scope.Command.ID || prior.Digest != w.Matching.RuinFollowup.PreviousDigest {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
