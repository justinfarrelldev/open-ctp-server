package engine

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Disclosed field moves may have several independent viable bodies in one
// callback. Publish only one ordinary command at a time. Replay begins at the
// actual first pending task; neither receipts nor checkpoints admit a body.
type NativeSourceMoveBatch struct {
	WorkBase       *NativeSourceBatchWork  `json:"work_base,omitempty"`
	PreviousDigest string                  `json:"previous_digest,omitempty"`
	First          []byte                  `json:"first"`
	Digest         string                  `json:"digest"`
	Offers         []NativeSourceMoveOffer `json:"offers"`
}
type NativeSourceBatchWork struct {
	Sequence uint64 `json:"sequence"`
	Hash     string `json:"hash"`
}
type NativeSourceMoveOffer struct {
	ExpectedWorkHash string `json:"expected_work_hash,omitempty"`
	DeferredGoal     string `json:"deferred_goal,omitempty"`
	WorkHash         string `json:"work_hash,omitempty"`
	TaskID           string `json:"task_id"`
	ArmyID           string `json:"army_id"`
	UnitID           string `json:"unit_id"`
	From             string `json:"from"`
	To               string `json:"to,omitempty"`
	CommandID        string `json:"command_id,omitempty"`
}

func cloneNativeSourceMoveBatch(b *NativeSourceMoveBatch) *NativeSourceMoveBatch {
	if b == nil {
		return nil
	}
	c := *b
	c.WorkBase = copyMapValue(b.WorkBase)
	c.First = slices.Clone(b.First)
	c.Offers = slices.Clone(b.Offers)
	return &c
}

// Execute_Task iterates committed agents in order, skipping dead or spent
// armies. The schedule stays pending until the last ordinary body returns or
// one path fails. IDs after the first distinguish commands in the same task.
func nativeSourceBatchCommandTaskID(task string, index int) string {
	if index == 0 {
		return task
	}
	return task + "-" + strconv.Itoa(index+1)
}

func nativeSourceBatchPrefix(task string, offers []NativeSourceMoveOffer) []NativeSourceMoveOffer {
	end := len(offers)
	for end > 0 && (offers[end-1].TaskID == task || strings.HasPrefix(offers[end-1].TaskID, task+"-")) {
		end--
	}
	return offers[end:]
}

func nativeSourceBatchAgent(cp retail.ScheduleCheckpoint, offers []NativeSourceMoveOffer) (*retail.ExecutionTask, []retail.AgentExecution, bool, error) {
	task := cp.Pending
	if !nativeSourceTaskCanAct(task) {
		return nil, nil, false, ErrNativeSourceFrameUnavailable
	}
	live := map[string]bool{}
	for _, sq := range cp.Input.Squads {
		for _, a := range sq.Agents {
			live[a.ID] = a.Executable && !a.Dead
		}
	}
	ready := make([]string, 0, len(task.AgentIDs))
	for _, id := range task.AgentIDs {
		if live[id] {
			ready = append(ready, id)
		}
	}
	prefix := nativeSourceBatchPrefix(task.ID, offers)
	if len(prefix) >= len(ready) {
		return nil, nil, false, ErrNativeSourceFrameUnavailable
	}
	var spent []retail.AgentExecution
	for i, o := range prefix {
		if o.ArmyID != ready[i] || o.TaskID != nativeSourceBatchCommandTaskID(task.ID, i) || o.To == "" {
			return nil, nil, false, ErrNativeSourceFrameUnavailable
		}
		spent = append(spent, retail.AgentExecution{AgentID: o.ArmyID})
	}
	selected := *task
	selected.ID = nativeSourceBatchCommandTaskID(task.ID, len(prefix))
	selected.AgentIDs = []string{ready[len(prefix)]}
	return &selected, spent, len(prefix)+1 == len(ready), nil
}

func resolveNativeSourceBatchOffer(ctx context.Context, s *retail.Schedule, prior []NativeSourceMoveOffer, offer NativeSourceMoveOffer) (*retail.Schedule, *retail.ExecutionTask, error) {
	cp := s.Checkpoint()
	agent, spent, last, err := nativeSourceBatchAgent(cp, prior)
	if err != nil || offer.ArmyID != agent.AgentIDs[0] || offer.TaskID != agent.ID {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	outcome := retail.ExecutionOutcome{TaskID: cp.Pending.ID, Status: retail.TaskFailed, Agents: spent}
	if offer.DeferredGoal != "" {
		if offer.DeferredGoal != cp.Pending.GoalID || offer.To != "" || offer.CommandID != "" || offer.WorkHash != "" {
			return nil, nil, ErrNativeSourceFrameUnavailable
		}
		outcome.Status = retail.TaskDeferred
	}
	if offer.To != "" {
		if !last {
			return s, cp.Pending, nil
		}
		outcome.Status = retail.TaskInProgress
		outcome.Agents = append(spent, retail.AgentExecution{AgentID: offer.ArmyID})
	}
	next, err := s.Resolve(ctx, outcome)
	if err != nil {
		return nil, nil, err
	}
	return nextNativeSourceFieldTask(ctx, next)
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
		if !nativeSourceScheduleGoal(cp, plan.GoalID, "GOAL_EXPLORE", "GOAL_GOODY_HUT", "GOAL_DEFEND", "GOAL_SETTLE_LAND", "GOAL_SETTLE_SEA") {
			return false
		}
		distinct[plan.GoalID] = true
	}
	for _, g := range goals {
		if nativeSourceUnrankedGoal(g) && !nativeSourceFieldGoal(g) {
			return false
		}
	}
	// Even a single objective can require contributions from several squads.
	return len(distinct) > 1 || cp.Pending != nil && !cp.Pending.Satisfied
}

// Founding, clearing on site, and entering a ruin have child-event writers.
// A first offer can use the original handler; never record a later one as failed.
var errNativeBatchChildOrder = fmt.Errorf("matched task requires child event: %w", ErrNativeSourceTurnCallbacksUnavailable)

// Re-enter the allocation with its actual commitments, used agents and plans.
// Only a new MatchResources callback can give the retained task a new identity.
func resumeNativeSourceMoveBatch(ctx context.Context, prior *NativeSourceMatchingPass, last *retail.Schedule, ref NativeSourceCallbackReference) (*NativeSourceMatchingPass, error) {
	old := prior.Callback
	if prior.Batch == nil || !nativeSourceRetainedCycleReferences(old, ref) {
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

func nativeSourceBatchWork(state State, actor string) *NativeSourceBatchWork {
	work, _ := findAIPlayerWork(state.AIControl, actor)
	return &NativeSourceBatchWork{Sequence: work.Sequence, Hash: work.ContentHash}
}

// Probe the actual first actionable order before choosing its writer. A
// founding, zero-step city order or ruin child stays with the existing path.
func (s *nativeSourceResolutionSession) startMoveBatch(w *NativeSourceSchedulerWork, goals []NativeSourceGoal, schedule *retail.Schedule, ref NativeSourceCallbackReference) (started, positive bool, err error) {
	cp := schedule.Checkpoint()
	if !nativeSourceMoveBatchEligible(cp, goals) {
		return false, false, nil
	}
	actionable, selected, err := nextNativeSourceFieldTask(s.ctx, schedule)
	if err != nil {
		return false, false, err
	}
	var first *NativeSourceMatchingTask
	if selected != nil {
		agent, _, _, err := nativeSourceBatchAgent(actionable.Checkpoint(), nil)
		if err != nil {
			return false, false, err
		}
		_, first, err = nativeSourceBatchTask(s.ctx, *s.state, s.actor, goals, agent, s.runtime)
		if err == errNativeBatchChildOrder {
			eligible, e := s.batchChildWriterEligible(schedule, goals, ref)
			if e != nil {
				return false, false, e
			}
			if eligible && selected.ID == cp.Pending.ID {
				return false, false, nil
			}
			err = nil
		}
		if err != nil {
			return false, false, err
		}
	}
	p := w.Matching
	p.Batch = &NativeSourceMoveBatch{First: slices.Clone(p.Checkpoint), Digest: p.Digest, WorkBase: nativeSourceBatchWork(*s.state, s.actor)}
	if err := installNativeSourceMatchingNoActionResult(w, cp, actionable, nil); err != nil {
		return false, false, err
	}
	if first != nil {
		return true, true, nil
	}
	positive, err = s.prepareMoveBatch(w, goals, ref)
	return true, positive, err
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
				next.Batch.WorkBase = nativeSourceBatchWork(*s.state, s.actor)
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
		agent, _, _, err := nativeSourceBatchAgent(before, p.Batch.Offers)
		if err != nil {
			return false, err
		}
		o, task, err := nativeSourceBatchTask(s.ctx, *s.state, s.actor, goals, agent, s.runtime)
		if err == errNativeBatchChildOrder {
			o.DeferredGoal = agent.GoalID
		} else if err != nil {
			return false, err
		}
		if task != nil {
			return true, nil
		}
		sch, _, err = resolveNativeSourceBatchOffer(s.ctx, sch, p.Batch.Offers, o)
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
	if p.Batch.WorkBase != nil {
		transition := a.origin.scope.Command.AI
		if transition == nil {
			return ErrNativeSourceFrameUnavailable
		}
		o.ExpectedWorkHash = transition.ExpectedHash
		o.WorkHash = transition.Next.ContentHash
	}
	if o.From == o.To || o.CommandID != NativeSourceMatchingCommandID(task.TaskID, ref) {
		return ErrNativeSourceFrameUnavailable
	}
	sch, _, err = resolveNativeSourceBatchOffer(context.Background(), sch, p.Batch.Offers, o)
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
