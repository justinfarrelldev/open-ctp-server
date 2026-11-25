package retail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
)

const ScheduleSchemaVersion = "ctp2-2003-ai-scheduler-v1"

type TaskStatus string

const (
	// TaskDeferred is observer scheduling, not a source GOAL_FAILED. A child
	// order that cannot be issued in this traversal records no force demand.
	TaskDeferred       TaskStatus = "observer-deferred"
	TaskFailed         TaskStatus = "failed"
	TaskNeedsTransport TaskStatus = "needs-transport"
	TaskAlreadyMoved   TaskStatus = "already-moved"
	TaskInProgress     TaskStatus = "in-progress"
	TaskComplete       TaskStatus = "complete"
)

type ScheduleIdentity struct {
	GameID       int64  `json:"game_id"`
	PlayerID     string `json:"player_id"`
	Turn         int64  `json:"turn"`
	RulesVersion string `json:"rules_version"`
	RulesHash    string `json:"rules_hash"`
	AIHash       string `json:"ai_hash"`
	// Pass distinguishes source matching phases within one actor turn. Omitting
	// zero preserves the existing v1 identity/task/checkpoint byte representation.
	Pass uint64 `json:"pass,omitempty"`
}
type ExecutionTask struct {
	ID          string   `json:"id"`
	GoalID      string   `json:"goal_id"`
	SquadID     string   `json:"squad_id"`
	AgentIDs    []string `json:"agent_ids"`
	Needed      Strength `json:"needed"`
	Committed   Strength `json:"committed"`
	Satisfied   bool     `json:"satisfied"`
	Incremental bool     `json:"incremental"`
	Complete    bool     `json:"complete"`
	CanExecute  bool     `json:"can_execute"`
}
type AgentExecution struct {
	AgentID    string
	Executable bool
}

// ExecutionOutcome is a task body's observation, not an authoritative command.
// Needed includes pathfinding's revised transport requirement. TransportBids are
// fresh, sparse bids for this goal's transport-capable squads; omission means BAD.
// Agent flags may only name this scheduler's already-owned agents. Structural
// validity is not proof that a future task producer respects viewer knowledge.
type ExecutionOutcome struct {
	TaskID        string
	Status        TaskStatus
	RemoveGoal    bool
	Needed        *Strength
	Agents        []AgentExecution
	TransportBids []AllocationBid
}
type ExecutionReceipt struct {
	TaskID      string `json:"task_id"`
	OutcomeHash string `json:"outcome_hash"`
}
type ScheduleCheckpoint struct {
	Schema      string            `json:"schema"`
	Identity    ScheduleIdentity  `json:"identity"`
	Input       AllocationInput   `json:"input"`
	Allocation  Allocation        `json:"allocation"`
	Cursor      int               `json:"cursor"`
	Serial      uint64            `json:"serial"`
	Pending     *ExecutionTask    `json:"pending"`
	LastReceipt *ExecutionReceipt `json:"last_receipt"`
	Done        bool              `json:"done"`
}

// Schedule is an immutable, resumable Match_Resources execution coordinator.
// It yields one task BEFORE matching later plans. It neither performs orders nor
// reads world state. Every transition owns its arrays and consumes no RNG or IO.
// Durable command+checkpoint transactions are the caller's separate obligation.
type Schedule struct{ checkpoint ScheduleCheckpoint }

func NewSchedule(ctx context.Context, identity ScheduleIdentity, input AllocationInput) (*Schedule, error) {
	if err := validateScheduleIdentity(identity); err != nil {
		return nil, err
	}
	owned := cloneAllocationInput(input)
	work, _, err := prepareAllocation(ctx, owned)
	if err != nil {
		return nil, err
	}
	return &Schedule{checkpoint: ScheduleCheckpoint{Schema: ScheduleSchemaVersion, Identity: identity, Input: owned, Allocation: work.result}}, nil
}
func (s *Schedule) Checkpoint() ScheduleCheckpoint {
	if s == nil {
		return ScheduleCheckpoint{}
	}
	return cloneScheduleCheckpoint(s.checkpoint)
}
func scheduleContext(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("scheduler requires context")
	}
	return ctx.Err()
}
func (s *Schedule) Next(ctx context.Context) (*Schedule, *ExecutionTask, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, nil, err
	}
	if s == nil {
		return nil, nil, fmt.Errorf("scheduler is unavailable")
	}
	next := &Schedule{checkpoint: s.Checkpoint()}
	cp := &next.checkpoint
	if cp.Done {
		return next, nil, nil
	}
	if cp.Pending != nil {
		return next, cloneExecutionTask(cp.Pending), nil
	}
	index, err := indexAllocation(ctx, cp.Input)
	if err != nil {
		return nil, nil, err
	}
	work, err := newAllocationWork(index, cp.Allocation)
	if err != nil {
		return nil, nil, err
	}
	for cp.Cursor < len(work.result.Plans) {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if len(work.result.Committed) >= index.alive {
			break
		}
		plan := work.result.Plans[cp.Cursor]
		if err := work.commitPlan(ctx, plan); err != nil {
			return nil, nil, err
		}
		if work.counts[plan.GoalID] == 0 {
			cp.Cursor++
			continue
		}
		if cp.Serial == math.MaxUint64 {
			return nil, nil, fmt.Errorf("scheduler task sequence exhausted")
		}
		cp.Serial++
		cp.Allocation = work.result
		cp.Pending = makeExecutionTask(*cp, work, plan)
		return next, cloneExecutionTask(cp.Pending), nil
	}
	selected := make([]AllocationGoal, 0, len(cp.Allocation.PrunedGoalIDs))
	for _, id := range cp.Allocation.PrunedGoalIDs {
		selected = append(selected, index.goals[id])
	}
	if err := work.finish(selected); err != nil {
		return nil, nil, err
	}
	cp.Allocation = work.result
	cp.Cursor = len(work.result.Plans)
	cp.Done = true
	return next, nil, nil
}
func makeExecutionTask(cp ScheduleCheckpoint, work *allocationWork, plan AllocationPlan) *ExecutionTask {
	goal := work.index.goals[plan.GoalID]
	task := &ExecutionTask{GoalID: goal.ID, SquadID: plan.SquadID, Needed: goal.Needed, Committed: work.have[goal.ID], Satisfied: Satisfied(goal.Needed, work.have[goal.ID], work.counts[goal.ID]), Incremental: goal.Incremental, Complete: goal.Complete || goal.Invalid}
	for _, c := range work.result.Committed {
		if c.GoalID == goal.ID {
			task.AgentIDs = append(task.AgentIDs, c.AgentID)
			task.CanExecute = task.CanExecute || work.index.agents[c.AgentID].Executable
		}
	}
	// Explicit JSON boundaries avoid ambiguous concatenated identifiers.
	raw, _ := json.Marshal(struct {
		Identity    ScheduleIdentity
		Serial      uint64
		Goal, Squad string
	}{cp.Identity, cp.Serial, goal.ID, plan.SquadID})
	sum := sha256.Sum256(raw)
	task.ID = "retail-task-" + hex.EncodeToString(sum[:])
	return task
}
func (s *Schedule) Resolve(ctx context.Context, outcome ExecutionOutcome) (*Schedule, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, err
	}
	if s == nil {
		return nil, fmt.Errorf("scheduler is unavailable")
	}
	raw, err := json.Marshal(outcome)
	if err != nil {
		return nil, fmt.Errorf("invalid task outcome: %w", err)
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	if previous := s.checkpoint.LastReceipt; previous != nil && previous.TaskID == outcome.TaskID {
		if previous.OutcomeHash != digest {
			return nil, fmt.Errorf("conflicting scheduler task receipt")
		}
		return &Schedule{checkpoint: s.Checkpoint()}, nil
	}
	next := &Schedule{checkpoint: s.Checkpoint()}
	cp := &next.checkpoint
	if cp.Done || cp.Pending == nil || cp.Pending.ID != outcome.TaskID {
		return nil, fmt.Errorf("scheduler task is stale or not pending")
	}
	index, err := indexAllocation(ctx, cp.Input)
	if err != nil {
		return nil, err
	}
	if err := validateExecutionOutcome(outcome, index, cp.Pending); err != nil {
		return nil, err
	}
	goalID := cp.Pending.GoalID
	for i := range cp.Input.Goals {
		if cp.Input.Goals[i].ID == goalID && outcome.Needed != nil {
			cp.Input.Goals[i].Needed = *outcome.Needed
		}
	}
	updates := make(map[string]bool, len(outcome.Agents))
	for _, update := range outcome.Agents {
		updates[update.AgentID] = update.Executable
	}
	for i := range cp.Input.Squads {
		for j := range cp.Input.Squads[i].Agents {
			agent := &cp.Input.Squads[i].Agents[j]
			if executable, ok := updates[agent.ID]; ok {
				agent.Executable = executable
			}
		}
	}
	index, err = indexAllocation(ctx, cp.Input)
	if err != nil {
		return nil, err
	}
	work, err := newAllocationWork(index, cp.Allocation)
	if err != nil {
		return nil, err
	}
	switch outcome.Status {
	case TaskAlreadyMoved, TaskInProgress:
		cp.Cursor++
	case TaskFailed, TaskDeferred:
		if err := work.rollback(goalID, outcome.Status == TaskFailed); err != nil {
			return nil, err
		}
		cp.Cursor++
	case TaskComplete:
		after := cp.Cursor
		for after < len(work.result.Plans) && work.result.Plans[after].GoalID == goalID {
			after++
		}
		if err := work.rollback(goalID, !outcome.RemoveGoal); err != nil {
			return nil, err
		}
		if outcome.RemoveGoal {
			var target bidPair
			if after < len(work.result.Plans) {
				target = bidPair{work.result.Plans[after].GoalID, work.result.Plans[after].SquadID}
			}
			retained := work.result.Plans[:0]
			for _, plan := range work.result.Plans {
				if plan.GoalID != goalID {
					retained = append(retained, plan)
				}
			}
			work.result.Plans = retained
			cp.Cursor = len(retained)
			for i, plan := range retained {
				if bidPairForPlan(plan) == target {
					cp.Cursor = i
					break
				}
			}
		} else {
			cp.Cursor = after
		}
		for i := range cp.Input.Goals {
			if cp.Input.Goals[i].ID == goalID {
				cp.Input.Goals[i].Complete = true
			}
		}
	case TaskNeedsTransport:
		found, err := recruitScheduleTransport(ctx, cp, work, goalID, outcome.TransportBids)
		if err != nil {
			return nil, err
		}
		if !found {
			if err := work.rollback(goalID, true); err != nil {
				return nil, err
			}
		}
		cp.Cursor++
	}
	cp.Allocation = work.result
	cp.Pending = nil
	cp.LastReceipt = &ExecutionReceipt{TaskID: outcome.TaskID, OutcomeHash: digest}
	return next, nil
}
func bidPairForPlan(plan AllocationPlan) bidPair { return bidPair{plan.GoalID, plan.SquadID} }
func validateExecutionOutcome(out ExecutionOutcome, index allocationIndex, task *ExecutionTask) error {
	switch out.Status {
	case TaskDeferred, TaskAlreadyMoved, TaskInProgress, TaskFailed, TaskComplete, TaskNeedsTransport:
	default:
		return fmt.Errorf("unknown scheduler task status")
	}
	if out.RemoveGoal && out.Status != TaskComplete {
		return fmt.Errorf("only completed tasks can remove goal matches")
	}
	if out.Status == TaskDeferred {
		if out.Needed != nil || len(out.Agents) >= len(task.AgentIDs) {
			return fmt.Errorf("deferred order cannot change demand or spend the entire force")
		}
		for _, a := range out.Agents {
			if a.Executable || !slices.Contains(task.AgentIDs, a.AgentID) {
				return fmt.Errorf("deferred order can only retain spent members of its own force")
			}
		}
	}
	if out.Needed != nil && !out.Needed.valid() {
		return fmt.Errorf("invalid revised goal strength")
	}
	if len(out.TransportBids) > 0 && out.Status != TaskNeedsTransport {
		return fmt.Errorf("unexpected transport bids")
	}
	seen := make(map[string]bool)
	for _, update := range out.Agents {
		if _, ok := index.agents[update.AgentID]; !ok || seen[update.AgentID] {
			return fmt.Errorf("invalid/duplicate owned agent execution update")
		}
		seen[update.AgentID] = true
	}
	seen = make(map[string]bool)
	for _, bid := range out.TransportBids {
		if _, ok := index.agents[bid.AgentID]; !ok || bid.GoalID != task.GoalID || index.classes[index.squadOf[bid.AgentID]]&ClassTransport == 0 || seen[bid.AgentID] {
			return fmt.Errorf("invalid/duplicate transport bid")
		}
		seen[bid.AgentID] = true
	}
	return nil
}

func recruitScheduleTransport(ctx context.Context, cp *ScheduleCheckpoint, work *allocationWork, goalID string, bids []AllocationBid) (bool, error) {
	fresh := make(map[string]Utility, len(bids))
	for _, bid := range bids {
		fresh[bid.AgentID] = bid.Value
	}
	positions := make(map[bidPair]int, len(cp.Input.Bids))
	for i, bid := range cp.Input.Bids {
		positions[bidPair{bid.GoalID, bid.AgentID}] = i
	}
	for _, squad := range cp.Input.Squads {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if work.index.classes[squad.ID]&ClassTransport == 0 {
			continue
		}
		for _, agent := range squad.Agents {
			value, ok := fresh[agent.ID]
			if !ok {
				value = BadUtility
			}
			pair := bidPair{goalID, agent.ID}
			work.index.bids[pair] = value
			if i, exists := positions[pair]; exists {
				cp.Input.Bids[i].Value = value
			} else {
				cp.Input.Bids = append(cp.Input.Bids, AllocationBid{GoalID: goalID, AgentID: agent.ID, Value: value})
			}
		}
	}
	goal := work.index.goals[goalID]
	existing := make(map[string]bool)
	for i, plan := range work.result.Plans {
		if plan.GoalID != goalID {
			continue
		}
		existing[plan.SquadID] = true
		if work.index.classes[plan.SquadID]&ClassTransport != 0 {
			work.result.Plans[i] = allocationPlan(goal, work.index.squads[plan.SquadID], plan.Bids, work.index)
		}
	}
	tail := cp.Cursor + 1
	sort.SliceStable(work.result.Plans[tail:], func(i, j int) bool { return work.result.Plans[tail+i].Utility > work.result.Plans[tail+j].Utility })
	// Sorting invalidates the meaning of a numeric insertion cursor. Start at the
	// actual sorted tail, not the source's pre-splice iterator to its former head.
	insertion := tail
	found := false
	for _, squad := range cp.Input.Squads {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if work.index.classes[squad.ID]&ClassTransport == 0 {
			continue
		}
		if existing[squad.ID] {
			found = true
			continue
		}
		plan := allocationPlan(goal, squad, nil, work.index)
		if plan.Utility <= BadUtility {
			continue
		}
		for insertion < len(work.result.Plans) && work.result.Plans[insertion].Utility > plan.Utility {
			insertion++
		}
		work.result.Plans = append(work.result.Plans, AllocationPlan{})
		copy(work.result.Plans[insertion+1:], work.result.Plans[insertion:])
		work.result.Plans[insertion] = plan
		existing[squad.ID] = true
		found = true // never erase an earlier successful squad
	}
	return found, nil
}

// PreferDeferredGoal retries an existing, freshly priced plan before ordinary
// traversal. This observer ordering never creates a plan or changes its bid.
func (s *Schedule) PreferDeferredGoal(goalID string) (*Schedule, error) {
	cp := s.Checkpoint()
	if s == nil || goalID == "" || cp.Done || cp.Cursor != 0 || cp.Serial != 0 || cp.Pending != nil || cp.LastReceipt != nil {
		return nil, fmt.Errorf("deferred priority requires a fresh traversal")
	}
	sort.SliceStable(cp.Allocation.Plans, func(i, j int) bool {
		return cp.Allocation.Plans[i].GoalID == goalID && cp.Allocation.Plans[j].GoalID != goalID
	})
	return &Schedule{checkpoint: cp}, nil
}
