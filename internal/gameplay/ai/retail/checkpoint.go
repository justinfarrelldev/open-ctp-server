package retail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/digest"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
)

const MaxScheduleCheckpointBytes = 8 << 20

func validScheduleHash(value string) bool {
	return digest.IsSHA256(value)
}
func validateScheduleIdentity(identity ScheduleIdentity) error {
	if identity.GameID < 1 || identity.Turn < 0 || strings.TrimSpace(identity.PlayerID) == "" || !utf8.ValidString(identity.PlayerID) || strings.TrimSpace(identity.RulesVersion) == "" || !utf8.ValidString(identity.RulesVersion) || !validScheduleHash(identity.RulesHash) || !validScheduleHash(identity.AIHash) {
		return fmt.Errorf("invalid scheduler game/actor/turn/rules/catalog identity")
	}
	return nil
}

// EncodeSchedule is a canonical, bounded scheduler-component checkpoint, not an
// authentication signature or a substitute for a command/checkpoint transaction.
func EncodeSchedule(schedule *Schedule) ([]byte, string, error) {
	if schedule == nil {
		return nil, "", fmt.Errorf("scheduler is unavailable")
	}
	cp := schedule.Checkpoint()
	if err := validateScheduleCheckpoint(context.Background(), cp, cp.Identity); err != nil {
		return nil, "", err
	}
	raw, err := json.Marshal(cp)
	if err != nil {
		return nil, "", err
	}
	if len(raw) > MaxScheduleCheckpointBytes {
		return nil, "", fmt.Errorf("scheduler checkpoint exceeds size limit")
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}

// An established Huge validation sweep spans active and retired work from
// seven empires: 35 large checkpoints at rev97. Keep at most 40 decoded
// large graphs and 10 MiB of their raw keys, independent of game count.
var decodedSchedules = replaycache.NewTiered[ScheduleCheckpoint](40, 256<<10)

// ReadSchedulePass reads an ordinal, not a validated identity. Sort must
// check its live event bounds and call DecodeSchedule with its own expected
// identity. Reuse only a scalar from an exact, previously decoded input.
func ReadSchedulePass[B ~[]byte | ~string](raw B, hash string) (uint64, error) {
	if cp, ok := replaycache.LookupTiered(decodedSchedules, raw, hash); ok {
		return cp.Identity.Pass, nil
	}
	var cp ScheduleCheckpoint
	if err := json.Unmarshal([]byte(raw), &cp); err != nil {
		return 0, err
	}
	return cp.Identity.Pass, nil
}

// DecodeScheduleCheckpoint returns a validated, independently writable replay for
// readers that inspect the data rather than advancing the execution machine.
func DecodeScheduleCheckpoint[B ~[]byte | ~string](ctx context.Context, raw B, hash string, expected ScheduleIdentity) (ScheduleCheckpoint, error) {
	s, err := DecodeSchedule(ctx, raw, hash, expected)
	if err != nil {
		return ScheduleCheckpoint{}, err
	}
	return s.checkpoint, nil
}

// OpenSchedule opens the immutable coordinator without acquiring writable
// checkpoint arrays. Checkpoint, Next, Resolve and PreferDeferredGoal detach
// their outputs before any write. Only exact background replay hits can share
// backing storage; never transfer this handle's private fields to a caller.
func OpenSchedule[B ~[]byte | ~string](ctx context.Context, raw B, hash string, expected ScheduleIdentity) (*Schedule, error) {
	return decodeSchedule(ctx, raw, hash, expected, true)
}

func DecodeSchedule[B ~[]byte | ~string](ctx context.Context, raw B, hash string, expected ScheduleIdentity) (*Schedule, error) {
	return decodeSchedule(ctx, raw, hash, expected, false)
}

func decodeSchedule[B ~[]byte | ~string](ctx context.Context, raw B, hash string, expected ScheduleIdentity, immutableHandle bool) (*Schedule, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, err
	}
	// Live/cancellable contexts must still observe all kernel checkpoints.
	if ctx == context.Background() {
		if cp, ok := replaycache.LookupTiered(decodedSchedules, raw, hash); ok && cp.Identity == expected {
			if !immutableHandle {
				cp = cloneScheduleCheckpoint(cp)
			}
			return &Schedule{checkpoint: cp}, nil
		}
	}
	if len(raw) == 0 || len(raw) > MaxScheduleCheckpointBytes || !validScheduleHash(hash) {
		return nil, fmt.Errorf("invalid scheduler checkpoint size/hash")
	}
	return decodeScheduleMiss(ctx, []byte(raw), hash, expected, immutableHandle)
}
func decodeScheduleMiss(ctx context.Context, raw []byte, hash string, expected ScheduleIdentity, immutableHandle bool) (*Schedule, error) {
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != hash {
		return nil, fmt.Errorf("scheduler checkpoint digest mismatch")
	}
	var cp ScheduleCheckpoint
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cp); err != nil {
		return nil, fmt.Errorf("scheduler checkpoint: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("scheduler checkpoint has trailing data")
	}
	if err := validateScheduleCheckpoint(ctx, cp, expected); err != nil {
		return nil, err
	}
	canonical, err := json.Marshal(cp)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(canonical, raw) {
		return nil, fmt.Errorf("scheduler checkpoint is not canonical")
	}
	if ctx == context.Background() && decodedSchedules.Eligible(raw, hash) {
		cached := cp
		if !immutableHandle {
			cached = cloneScheduleCheckpoint(cp)
		}
		decodedSchedules.Put(raw, hash, cached)
	}
	return &Schedule{checkpoint: cp}, nil
}
func validateScheduleCheckpoint(ctx context.Context, cp ScheduleCheckpoint, expected ScheduleIdentity) error {
	if err := scheduleContext(ctx); err != nil {
		return err
	}
	if err := validateScheduleIdentity(expected); err != nil {
		return err
	}
	if cp.Schema != ScheduleSchemaVersion || cp.Identity != expected {
		return fmt.Errorf("scheduler checkpoint schema/identity mismatch")
	}
	index, err := indexAllocation(ctx, cp.Input)
	if err != nil {
		return err
	}
	// Revalidate limit arithmetic and strategy/type closure without replacing the
	// saved evaluated set: completion during execution can legitimately change
	// what a future Process_Goal_Changes phase would select.
	if _, err := pruneAllocation(ctx, cp.Input); err != nil {
		return err
	}
	if cp.Cursor < 0 || cp.Cursor > len(cp.Allocation.Plans) || cp.Done && (cp.Pending != nil || cp.Cursor != len(cp.Allocation.Plans)) {
		return fmt.Errorf("invalid scheduler checkpoint cursor/terminal state")
	}
	if cp.Serial > uint64(len(cp.Input.Goals))*uint64(len(cp.Input.Squads)) || cp.Serial > 0 && cp.Pending == nil && cp.LastReceipt == nil {
		return fmt.Errorf("invalid scheduler checkpoint task sequence")
	}
	if cp.LastReceipt != nil && (cp.Serial == 0 || !strings.HasPrefix(cp.LastReceipt.TaskID, "retail-task-") || !validScheduleHash(strings.TrimPrefix(cp.LastReceipt.TaskID, "retail-task-")) || !validScheduleHash(cp.LastReceipt.OutcomeHash)) {
		return fmt.Errorf("invalid scheduler receipt")
	}
	if !cp.Allocation.Needed.valid() || cp.Allocation.HighestUndercommitted < BadUtility || cp.Allocation.HighestUndercommitted > MaxUtility {
		return fmt.Errorf("invalid scheduler demand")
	}
	eligible := make(map[string]bool)
	for _, id := range cp.Allocation.PrunedGoalIDs {
		if _, ok := index.goals[id]; !ok || eligible[id] {
			return fmt.Errorf("invalid/duplicate evaluated goal")
		}
		eligible[id] = true
	}
	pairs := make(map[bidPair]bool)
	for _, plan := range cp.Allocation.Plans {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, ok := index.squads[plan.SquadID]; !ok || !eligible[plan.GoalID] {
			return fmt.Errorf("scheduler plan has missing/unevaluated reference")
		}
		class := index.classes[plan.SquadID]
		required := index.goals[plan.GoalID].RequiredClass
		if required&class != required && class&ClassTransport == 0 {
			return fmt.Errorf("scheduler plan has incompatible class")
		}
		pair := bidPairForPlan(plan)
		if pairs[pair] {
			return fmt.Errorf("duplicate scheduler plan")
		}
		pairs[pair] = true
		seen := make(map[string]bool)
		values := make([]Utility, 0, len(plan.Bids))
		for _, bid := range plan.Bids {
			agent, ok := index.agents[bid.AgentID]
			if !ok || agent.Dead || bid.GoalID != plan.GoalID || index.squadOf[bid.AgentID] != plan.SquadID || seen[bid.AgentID] {
				return fmt.Errorf("invalid scheduler agent match")
			}
			seen[bid.AgentID] = true
			values = append(values, bid.Value)
		}
		if len(values) == 0 {
			return fmt.Errorf("empty scheduler plan")
		}
		for _, agent := range index.squads[plan.SquadID].Agents {
			if !agent.Dead && !seen[agent.ID] {
				return fmt.Errorf("incomplete scheduler plan")
			}
		}
		value, _ := PlanUtility(values)
		if plan.Utility != value {
			return fmt.Errorf("inconsistent scheduler plan mean")
		}
	}
	for _, c := range cp.Allocation.Committed {
		agent, ok := index.agents[c.AgentID]
		if !ok || agent.Dead || !pairs[bidPair{c.GoalID, index.squadOf[c.AgentID]}] {
			return fmt.Errorf("committed agent has no scheduler plan")
		}
	}
	work, err := newAllocationWork(index, cp.Allocation)
	if err != nil {
		return err
	}
	if id := cp.Allocation.ReleasedGoalID; id != "" && (!cp.Done || !eligible[id] || work.counts[id] != 0) {
		return fmt.Errorf("invalid released-undercommit state")
	}
	if cp.Pending != nil {
		if cp.Done || cp.Serial == 0 || cp.Cursor == len(cp.Allocation.Plans) {
			return fmt.Errorf("invalid pending scheduler task")
		}
		plan := cp.Allocation.Plans[cp.Cursor]
		if work.counts[plan.GoalID] == 0 || !reflect.DeepEqual(cp.Pending, makeExecutionTask(cp, work, plan)) {
			return fmt.Errorf("inconsistent pending scheduler task")
		}
	}
	return nil
}

func cloneScheduleSlice[T any](input []T) []T {
	if input == nil {
		return nil
	}
	return append(make([]T, 0, len(input)), input...)
}

// SquadInputs returns only the original squad/agent rows, in source order.
func (s *Schedule) SquadInputs() []AllocationSquad {
	if s == nil {
		return nil
	}
	return cloneScheduleSquads(s.checkpoint.Input.Squads)
}

// StrengthWrites returns the ordered agent-cache writes, independent of s.
func (s *Schedule) StrengthWrites() []AllocationStrengthWrite {
	if s == nil {
		return nil
	}
	return cloneScheduleSlice(s.checkpoint.Allocation.StrengthWrites)
}

// Finished reports whether traversal ended without an outstanding task.
func (s *Schedule) Finished() bool {
	return s != nil && s.checkpoint.Done && s.checkpoint.Pending == nil
}

// SquadIDs yields the input IDs in order without exposing writable squad rows.
func (s *Schedule) SquadIDs(yield func(string) bool) {
	if s != nil {
		for _, squad := range s.checkpoint.Input.Squads {
			if !yield(squad.ID) {
				return
			}
		}
	}
}

func cloneScheduleSquads(rows []AllocationSquad) []AllocationSquad {
	out := cloneScheduleSlice(rows)
	for i := range out {
		out[i].Agents = cloneScheduleSlice(out[i].Agents)
	}
	return out
}

func cloneAllocationInput(input AllocationInput) AllocationInput {
	input.FreshStrengths = cloneScheduleSlice(input.FreshStrengths)
	input.Budgets = cloneScheduleSlice(input.Budgets)
	input.Goals = cloneScheduleSlice(input.Goals)
	input.Squads = cloneScheduleSquads(input.Squads)
	input.Bids = cloneScheduleSlice(input.Bids)
	input.Initial = cloneScheduleSlice(input.Initial)
	input.Previous = cloneScheduleSlice(input.Previous)
	for i := range input.Previous {
		input.Previous[i].Bids = cloneScheduleSlice(input.Previous[i].Bids)
	}
	if input.PriorDemand != nil {
		demand := *input.PriorDemand
		input.PriorDemand = &demand
	}
	return input
}
func cloneExecutionTask(task *ExecutionTask) *ExecutionTask {
	if task == nil {
		return nil
	}
	copy := *task
	copy.AgentIDs = cloneScheduleSlice(task.AgentIDs)
	return &copy
}

// CloneAllocationReplay gives the caller independent ownership of the pure
// kernel's input and output, including nested bid and agent lists.
func CloneAllocationReplay(input AllocationInput, allocation Allocation) (AllocationInput, Allocation) {
	allocation.StrengthWrites = cloneScheduleSlice(allocation.StrengthWrites)
	allocation.PrunedGoalIDs = cloneScheduleSlice(allocation.PrunedGoalIDs)
	allocation.Plans = cloneScheduleSlice(allocation.Plans)
	for i := range allocation.Plans {
		allocation.Plans[i].Bids = cloneScheduleSlice(allocation.Plans[i].Bids)
	}
	allocation.Committed = cloneScheduleSlice(allocation.Committed)
	return cloneAllocationInput(input), allocation
}

func cloneScheduleCheckpoint(cp ScheduleCheckpoint) ScheduleCheckpoint {
	cp.Input, cp.Allocation = CloneAllocationReplay(cp.Input, cp.Allocation)
	cp.Pending = cloneExecutionTask(cp.Pending)
	if cp.LastReceipt != nil {
		receipt := *cp.LastReceipt
		cp.LastReceipt = &receipt
	}
	return cp
}
