package engine

import (
	"bytes"
	"context"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Disclosed field moves may have several independent viable bodies in one
// callback. Publish only one ordinary command at a time. Replay begins at the
// actual first pending task; neither receipts nor checkpoints admit a body.
type NativeSourceMoveBatch struct {
	PreviousDigest string                  `json:"previous_digest,omitempty"`
	First          []byte                  `json:"first"`
	Digest         string                  `json:"digest"`
	Offers         []NativeSourceMoveOffer `json:"offers"`
}
type NativeSourceMoveOffer struct {
	TaskID    string `json:"task_id"`
	ArmyID    string `json:"army_id"`
	UnitID    string `json:"unit_id"`
	From      string `json:"from"`
	To        string `json:"to,omitempty"`
	CommandID string `json:"command_id,omitempty"`
}

func cloneNativeSourceMoveBatch(b *NativeSourceMoveBatch) *NativeSourceMoveBatch {
	if b == nil {
		return nil
	}
	c := *b
	c.First = slices.Clone(b.First)
	c.Offers = slices.Clone(b.Offers)
	return &c
}
func advanceNativeSourceMoveBatch(ctx context.Context, s *retail.Schedule, id, army string, moved bool) (*retail.Schedule, *retail.ExecutionTask, error) {
	t := s.Checkpoint().Pending
	if !nativeSourceTaskCanAct(t) || t.ID != id || !slices.Equal(t.AgentIDs, []string{army}) {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	o := retail.ExecutionOutcome{TaskID: id, Status: retail.TaskFailed}
	if moved {
		o.Status = retail.TaskInProgress
		o.Agents = []retail.AgentExecution{{AgentID: army, Executable: false}}
	}
	next, err := s.Resolve(ctx, o)
	if err != nil {
		return nil, nil, err
	}
	return nextNativeSourceFieldTask(ctx, next)
}
func validateNativeSourceMoveBatch(state State, w *NativeSourceSchedulerWork, p *NativeSourceMatchingPass, cp retail.ScheduleCheckpoint) error {
	b := p.Batch
	if b == nil || len(b.Offers) > len(cp.Allocation.Plans) || p.Human || p.NoMatch || p.Move != nil || p.ClearOnly != nil || p.Founding != nil || p.Paired != nil || p.Completion != nil || p.NoActionTail != nil || p.RuinFollowup != nil || p.SelectionBounds != nil {
		return ErrNativeSourceFrameUnavailable
	}
	ctx := context.Background()
	s, err := retail.DecodeSchedule(ctx, b.First, b.Digest, cp.Identity)
	if err != nil {
		return err
	}
	first := s.Checkpoint()
	if b.PreviousDigest != "" {
		var prior *NativeSourceMatchingPass
		for _, old := range w.MatchingHistory {
			if old == nil {
				return ErrNativeSourceFrameUnavailable
			}
			if old.Callback.FrameGeneration >= p.Callback.FrameGeneration {
				break
			}
			prior = old
		}
		if prior == nil || prior.Digest != b.PreviousDigest {
			return ErrNativeSourceFrameUnavailable
		}
		id := first.Identity
		id.Pass = prior.Callback.EventSerial
		last, err := retail.DecodeSchedule(ctx, prior.Checkpoint, prior.Digest, id)
		if err != nil {
			return err
		}
		replayed, err := resumeNativeSourceMoveBatch(ctx, prior, last, p.Callback)
		if err != nil {
			return err
		}
		if replayed.Digest != b.Digest {
			return ErrNativeSourceFrameUnavailable
		}
	} else {
		if !nativeSourceMoveBatchEligible(first, nil) || first.Serial != 1 || first.Pending == nil || first.Done || first.LastReceipt != nil {
			return ErrNativeSourceFrameUnavailable
		}
		initial, err := retail.NewSchedule(ctx, first.Identity, first.Input)
		if err != nil {
			return err
		}
		initial, _, err = initial.Next(ctx)
		if err != nil {
			return err
		}
		_, digest, err := retail.EncodeSchedule(initial)
		if err != nil || digest != b.Digest {
			return ErrNativeSourceFrameUnavailable
		}
	}
	for _, o := range b.Offers {
		// A later command may have moved or consumed the unit; do not
		// compare an archived destination to the current physical position.
		army, live := armyByID(&state, o.ArmyID)
		bound := live && army.OwnerID == p.Callback.Actor && slices.Equal(army.UnitIDs, []string{o.UnitID})
		if !bound {
			bound = slices.ContainsFunc(w.AgentDeaths, func(d NativeSourceAgentDeath) bool {
				return d.UnitID == o.UnitID && d.ArmyID == o.ArmyID && d.Callback.Actor == p.Callback.Actor && d.Callback.FrameGeneration > p.Callback.FrameGeneration
			})
		}
		from, exists := tileByID(state, o.From)
		if !bound || !exists {
			return ErrNativeSourceFrameUnavailable
		}
		ok := o.To != ""
		if ok {
			to, exists := tileByID(state, o.To)
			if !exists || !state.adjacent(from, to) {
				return ErrNativeSourceFrameUnavailable
			}
		}
		if !physicalBodyToken(o.UnitID) || !physicalBodyToken(o.From) || ok && (o.From == o.To || !physicalBodyToken(o.To) || o.CommandID != NativeSourceMatchingCommandID(o.TaskID, p.Callback)) || !ok && o.CommandID != "" {
			return ErrNativeSourceFrameUnavailable
		}
		s, _, err = advanceNativeSourceMoveBatch(ctx, s, o.TaskID, o.ArmyID, ok)
		if err != nil {
			return err
		}
	}
	raw, digest, err := retail.EncodeSchedule(s)
	if err != nil || digest != p.Digest || !bytes.Equal(raw, p.Checkpoint) {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
func batchOwnsRound(w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	if w == nil || w.Matching == nil || w.Matching.Batch == nil {
		return false
	}
	old := w.Matching.Callback
	return old.Actor == ref.Actor && old.FrameTurn == ref.FrameTurn && old.PlayerRound == ref.PlayerRound && old.ParticipantInvocation == ref.ParticipantInvocation && old.MatchCycle <= ref.MatchCycle
}
func nativeSourceMoveBatchEligible(cp retail.ScheduleCheckpoint, goals []NativeSourceGoal) bool {
	if len(cp.Input.Squads) < 2 || len(cp.Allocation.Plans) < 2 || len(cp.Allocation.Committed) != 1 {
		return false
	}
	distinct := map[string]bool{}
	for _, plan := range cp.Allocation.Plans {
		if !nativeSourceScheduleGoal(cp, plan.GoalID, "GOAL_EXPLORE") {
			return false
		}
		distinct[plan.GoalID] = true
	}
	for _, g := range goals {
		if nativeSourceUnrankedGoal(g) && !nativeSourceFieldGoal(g) {
			return false
		}
	}
	return len(distinct) > 1
}

// Recheck the next selected agent and observed route after each preceding
// physical movement. A genuinely unreachable or visited exploration target is
// a failed offer, not a PASS and not success of any other army.
func nativeSourceBatchTask(ctx context.Context, s State, actor string, goals []NativeSourceGoal, t *retail.ExecutionTask, r *rules.RuntimeRules) (NativeSourceMoveOffer, *NativeSourceMatchingTask, error) {
	var o NativeSourceMoveOffer
	if !nativeSourceTaskCanAct(t) || len(t.AgentIDs) != 1 {
		return o, nil, ErrNativeSourceFrameUnavailable
	}
	army, ok := armyByID(&s, t.AgentIDs[0])
	if !ok || army.OwnerID != actor || len(army.UnitIDs) != 1 {
		return o, nil, ErrNativeSourceFrameUnavailable
	}
	u, ok := unitByID(s, army.UnitIDs[0])
	if !ok || u.OwnerID != actor {
		return o, nil, ErrNativeSourceFrameUnavailable
	}
	o = NativeSourceMoveOffer{TaskID: t.ID, ArmyID: army.ID, UnitID: u.ID, From: u.TileID}
	for _, g := range goals {
		if nativeSourceGoalAllocationID(g) != t.GoalID || g.TypeID != "GOAL_EXPLORE" {
			continue
		}
		target, ok := nativeSourceSettlementPosition(s, g)
		if !ok {
			return o, nil, ErrNativeSourceFrameUnavailable
		}
		if slices.ContainsFunc(s.Fog, func(row FogObservation) bool { return row.PlayerID == actor && row.TileID == target.ID }) {
			return o, nil, nil
		}
		step, ok, err := nativeSourceExploreStep(ctx, s, actor, g, army.ID, r)
		if err == nil && ok && step.Ruin != nil {
			return o, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		if err != nil || !ok {
			return o, nil, err
		}
		return o, &NativeSourceMatchingTask{TaskID: t.ID, GoalID: t.GoalID, GoalTypeID: g.TypeID, OrderID: "ORDER_MOVE", UnitID: u.ID, NextTileID: step.ID}, nil
	}
	return o, nil, ErrNativeSourceFrameUnavailable
}

// Re-enter the allocation with its actual commitments, used agents and plans.
// Only a new MatchResources callback can give the retained task a new identity.
func resumeNativeSourceMoveBatch(ctx context.Context, prior *NativeSourceMatchingPass, last *retail.Schedule, ref NativeSourceCallbackReference) (*NativeSourceMatchingPass, error) {
	old := prior.Callback
	if prior.Batch == nil || ref.Actor != old.Actor || ref.FrameTurn != old.FrameTurn || ref.PlayerRound != old.PlayerRound || ref.ParticipantInvocation != old.ParticipantInvocation || ref.MatchCycle != old.MatchCycle+1 || ref.FrameGeneration <= old.FrameGeneration {
		return nil, ErrNativeSourceFrameUnavailable
	}
	id := last.Checkpoint().Identity
	id.Pass = ref.EventSerial
	next, err := retail.ResumeRetainedCycle(ctx, last, id, nil)
	if err != nil {
		return nil, err
	}
	next, _, err = nextNativeSourceFieldTask(ctx, next)
	if err != nil {
		return nil, err
	}
	raw, digest, err := retail.EncodeSchedule(next)
	if err != nil {
		return nil, err
	}
	return &NativeSourceMatchingPass{Callback: ref, Checkpoint: raw, Digest: digest, Batch: &NativeSourceMoveBatch{First: raw, Digest: digest, PreviousDigest: prior.Digest}}, nil
}

func (s *nativeSourceResolutionSession) prepareMoveBatch(w *NativeSourceSchedulerWork, goals []NativeSourceGoal, ref NativeSourceCallbackReference) (bool, error) {
	p := w.Matching
	sch, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, p, s.runtime)
	if err != nil {
		return false, err
	}
	for {
		before := sch.Checkpoint()
		if before.Done {
			if ref != p.Callback {
				if len(w.MatchingHistory) >= maxNativeSourceGoals {
					return false, ErrNativeSourceFrameUnavailable
				}
				next, err := resumeNativeSourceMoveBatch(s.ctx, p, sch, ref)
				if err != nil {
					return false, err
				}
				retained, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, next, s.runtime)
				if err != nil {
					return false, err
				}
				w.MatchingHistory = append(w.MatchingHistory, p)
				w.Matching = next
				if err := installNativeSourceMatchingNoActionResult(w, before, retained, nil); err != nil {
					return false, err
				}
				p, sch = next, retained
				continue
			}
			return false, nil
		}
		if p.Callback != ref {
			return false, ErrNativeSourceFrameUnavailable
		}
		o, task, err := nativeSourceBatchTask(s.ctx, *s.state, s.actor, goals, before.Pending, s.runtime)
		if err != nil {
			return false, err
		}
		if task != nil {
			return true, nil
		}
		sch, _, err = advanceNativeSourceMoveBatch(s.ctx, sch, o.TaskID, o.ArmyID, false)
		if err != nil {
			return false, err
		}
		p.Batch.Offers = append(p.Batch.Offers, o)
		if err := installNativeSourceMatchingNoActionResult(w, before, sch, nil); err != nil {
			return false, err
		}
	}
}
func finishNativeSourceBatchMove(s *State, a *NativeParticipantProgressAdmission, event string, r *rules.RuntimeRules) error {
	if a.origin == nil || a.origin.scope.SourceCallback == nil || event != EventUnitMoved {
		return ErrNativeSourceFrameUnavailable
	}
	ref := *a.origin.scope.SourceCallback
	task := a.batchTask
	u, ok := unitByID(*s, task.UnitID)
	if !ok || u.OwnerID != ref.Actor || u.TileID != task.NextTileID {
		return ErrNativeSourceFrameUnavailable
	}
	player, _ := playerByIDValue(*s, ref.Actor)
	w := s.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	p := w.Matching
	sch, err := nativeSourceMatchingSchedule(context.Background(), *s, ref.Actor, p, r)
	if err != nil {
		return err
	}
	if p.Batch == nil || p.Callback != ref {
		return ErrNativeSourceFrameUnavailable
	}
	before := sch.Checkpoint()
	o := NativeSourceMoveOffer{TaskID: task.TaskID, ArmyID: u.ArmyID, UnitID: u.ID, From: a.batchFrom, To: u.TileID, CommandID: a.origin.scope.Command.ID}
	if o.From == o.To || o.CommandID != NativeSourceMatchingCommandID(task.TaskID, ref) {
		return ErrNativeSourceFrameUnavailable
	}
	sch, _, err = advanceNativeSourceMoveBatch(context.Background(), sch, o.TaskID, o.ArmyID, true)
	if err != nil {
		return err
	}
	p.Batch.Offers = append(p.Batch.Offers, o)
	if err := installNativeSourceMatchingNoActionResult(w, before, sch, nil); err != nil {
		return err
	}
	markNativeSourceSquadExecuted(w, o.ArmyID)
	army, ok := armyByID(s, o.ArmyID)
	if !ok || army.NativeBegin == nil {
		return ErrNativeSourceFrameUnavailable
	}
	army.NativeBegin.ExecutedThisTurn = true
	return nil
}
