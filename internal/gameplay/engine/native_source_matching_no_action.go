package engine

import (
	"bytes"
	"context"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
)

// NativeSourceMatchingNoActionTail is historical DATA, never body authority.
// Both boundaries are canonical component bytes: replay must reproduce the
// physical Resolve before consuming the ordered source AlreadyMoved tasks.
type NativeSourceMatchingNoActionTail struct {
	Callback           NativeSourceCallbackReference `json:"callback"`
	BeforeCheckpoint   []byte                        `json:"before_checkpoint"`
	BeforeDigest       string                        `json:"before_digest"`
	PhysicalCheckpoint []byte                        `json:"physical_checkpoint"`
	PhysicalDigest     string                        `json:"physical_digest"`
	TaskIDs            []string                      `json:"task_ids"`
}

func (p *NativeSourceMatchingNoActionTail) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceMatchingNoActionTail
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceMatchingNoActionTail(next)
	return nil
}

func cloneNativeSourceMatchingNoActionTail(p *NativeSourceMatchingNoActionTail) *NativeSourceMatchingNoActionTail {
	if p == nil {
		return nil
	}
	next := *p
	next.BeforeCheckpoint = append([]byte(nil), p.BeforeCheckpoint...)
	next.PhysicalCheckpoint = append([]byte(nil), p.PhysicalCheckpoint...)
	next.TaskIDs = append([]string(nil), p.TaskIDs...)
	return &next
}

// CTPGoal::Execute_Task825–835 tests TotallyComplete FIRST, then returns
// ALREADY_MOVED for !Can_Be_Executed, before accessing any physical agent body.
// No flag, demand, removal, action quota or order is written by that branch.
func drainNativeSourceMatchingNoActionTail(ctx context.Context, schedule *retail.Schedule) (*retail.Schedule, []string, error) {
	if ctx == nil || schedule == nil {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	start := schedule.Checkpoint()
	if start.Pending != nil || start.Done {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	limit := len(start.Allocation.Plans) - start.Cursor
	if limit < 0 {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	var tasks []string
	for step := 0; step <= limit; step++ {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		previous := schedule.Checkpoint()
		nextSchedule, task, err := schedule.Next(ctx)
		if err != nil {
			return nil, nil, err
		}
		current := nextSchedule.Checkpoint()
		if task == nil {
			if !current.Done || current.Pending != nil || current.Cursor != len(current.Allocation.Plans) {
				return nil, nil, ErrNativeSourceFrameUnavailable
			}
			return nextSchedule, tasks, nil
		}
		if task.Complete || task.CanExecute || current.Cursor < previous.Cursor || current.Serial != previous.Serial+1 {
			return nil, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		resolved, err := nextSchedule.Resolve(ctx, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskAlreadyMoved})
		if err != nil {
			return nil, nil, err
		}
		if after := resolved.Checkpoint(); after.Pending != nil || after.Cursor != current.Cursor+1 || after.Serial != current.Serial {
			return nil, nil, ErrNativeSourceFrameUnavailable
		}
		tasks = append(tasks, task.ID)
		schedule = resolved
	}
	return nil, nil, ErrNativeSourceTurnCallbacksUnavailable
}

func resolveNativeSourceMatchingNoActionTail(ctx context.Context, before *retail.Schedule, outcome retail.ExecutionOutcome, ref NativeSourceCallbackReference) (*retail.Schedule, *NativeSourceMatchingNoActionTail, error) {
	if ctx == nil || before == nil {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	task := before.Checkpoint().Pending
	if task == nil || task.Complete || !task.CanExecute || len(task.AgentIDs) != 1 || !reflect.DeepEqual(outcome, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: task.AgentIDs[0], Executable: false}}}) {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	physical, err := before.Resolve(ctx, outcome)
	if err != nil {
		return nil, nil, err
	}
	terminal, tasks, err := drainNativeSourceMatchingNoActionTail(ctx, physical)
	if err != nil {
		return nil, nil, err
	}
	if len(tasks) == 0 {
		return terminal, nil, nil
	} // retain the old singleton format
	raw, digest, err := retail.EncodeSchedule(before)
	if err != nil {
		return nil, nil, err
	}
	physicalRaw, physicalDigest, err := retail.EncodeSchedule(physical)
	if err != nil {
		return nil, nil, err
	}
	return terminal, &NativeSourceMatchingNoActionTail{Callback: ref, BeforeCheckpoint: raw, BeforeDigest: digest, PhysicalCheckpoint: physicalRaw, PhysicalDigest: physicalDigest, TaskIDs: tasks}, nil
}

// All three outputs are private products of replay, never caller witnesses.
// The pending checkpoint fixes the task and its single agent; those joins
// and the first-task constraint are rechecked even on a hit.
type replayedNoActionTail struct {
	physical encodedTransitionCheckpoint
	terminal retail.ScheduleCheckpoint
	tasks    []string
}

var noActionTailTransitions = replaycache.NewTiered[replayedNoActionTail](4, maxMoveReplayCheckpointBytes)

func replayNativeSourceMatchingNoActionTail(ctx context.Context, p *NativeSourceMatchingNoActionTail, ref NativeSourceCallbackReference, cp retail.ScheduleCheckpoint, taskID, armyID string) error {
	_, err := replayNativeSourceMatchingNoActionTailFromPending(ctx, p, ref, cp, taskID, armyID, true, nil)
	return err
}

// A move or clear caller can supply the coordinator it just opened after
// comparing both original checkpoint bytes and digest with the tail. Return
// the actual pending task's satisfaction, not a field of a cached result.
func replayNativeSourceMatchingNoActionTailFromPending(ctx context.Context, p *NativeSourceMatchingNoActionTail, ref NativeSourceCallbackReference, cp retail.ScheduleCheckpoint, taskID, armyID string, firstTask bool, before *retail.Schedule) (bool, error) {
	if p == nil || p.Callback != ref || len(p.TaskIDs) == 0 || len(p.TaskIDs) > len(cp.Allocation.Plans) || cp.Identity.PlayerID != ref.Actor || ref.EventActor != ref.Actor || cp.Identity.Turn != int64(ref.FrameTurn) || cp.Identity.Pass != ref.EventSerial || cp.Identity.RulesHash != ref.RulesHash || cp.Identity.AIHash != ref.ProgramHash {
		return false, ErrNativeSourceFrameUnavailable
	}
	if before == nil {
		var err error
		before, err = retail.OpenSchedule(ctx, p.BeforeCheckpoint, p.BeforeDigest, cp.Identity)
		if err != nil {
			return false, err
		}
	}
	first := before.Checkpoint()
	task := first.Pending
	if first.Done || (firstTask && (first.Serial != 1 || first.LastReceipt != nil)) || task == nil || task.ID != taskID || task.Complete || !task.CanExecute || len(task.AgentIDs) != 1 || task.AgentIDs[0] != armyID {
		return false, ErrNativeSourceFrameUnavailable
	}
	cacheable := ctx == context.Background() && noActionTailTransitions.Eligible(p.BeforeCheckpoint, p.BeforeDigest)
	if cacheable {
		if hit, ok := noActionTailTransitions.Get(p.BeforeCheckpoint, p.BeforeDigest); ok {
			if !hit.physical.matches(p.PhysicalCheckpoint, p.PhysicalDigest) || !slices.Equal(hit.tasks, p.TaskIDs) || !reflect.DeepEqual(hit.terminal, cp) {
				return false, ErrNativeSourceFrameUnavailable
			}
			return task.Satisfied, nil
		}
	}
	physical, err := before.Resolve(ctx, retail.ExecutionOutcome{TaskID: taskID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: armyID, Executable: false}}})
	if err != nil {
		return false, err
	}
	raw, digest, err := retail.EncodeSchedule(physical)
	if err != nil {
		return false, err
	}
	if !bytes.Equal(raw, p.PhysicalCheckpoint) || digest != p.PhysicalDigest {
		return false, ErrNativeSourceFrameUnavailable
	}
	terminal, tasks, err := drainNativeSourceMatchingNoActionTail(ctx, physical)
	if err != nil {
		return false, err
	}
	result := terminal.Checkpoint()
	if !slices.Equal(tasks, p.TaskIDs) || !reflect.DeepEqual(result, cp) {
		return false, ErrNativeSourceFrameUnavailable
	}
	if cacheable && len(raw) <= maxMoveReplayCheckpointBytes {
		noActionTailTransitions.Put(p.BeforeCheckpoint, p.BeforeDigest, replayedNoActionTail{physical: encodedTransitionCheckpoint{string(raw), digest}, terminal: result, tasks: tasks})
	}
	return task.Satisfied, nil
}

// Publish only the new actual commit-attempt strength writes; the prefix was
// already applied when the first task was yielded. Cleanup may release an
// undercommitted goal even though every remaining task returned AlreadyMoved.
func installNativeSourceMatchingNoActionResult(work *NativeSourceSchedulerWork, before retail.ScheduleCheckpoint, after *retail.Schedule, witness *NativeSourceMatchingNoActionTail) error {
	r := matchingResultWire{schedule: after}
	return r.installNoActionResult(work, before, witness)
}

func (r *matchingResultWire) installNoActionResult(work *NativeSourceSchedulerWork, before retail.ScheduleCheckpoint, witness *NativeSourceMatchingNoActionTail) error {
	cp := r.schedule.Checkpoint()
	old := len(before.Allocation.StrengthWrites)
	if work == nil || work.Matching == nil || old > len(cp.Allocation.StrengthWrites) || !slices.Equal(before.Allocation.StrengthWrites, cp.Allocation.StrengthWrites[:old]) {
		return ErrNativeSourceFrameUnavailable
	}
	for _, write := range cp.Allocation.StrengthWrites[old:] {
		found := false
		for i := range work.Squads {
			for j := range work.Squads[i].Agents {
				a := &work.Squads[i].Agents[j]
				if a.ID == write.AgentID {
					if found || a.Strength != write.Before {
						return ErrNativeSourceFrameUnavailable
					}
					a.Strength = write.After
					found = true
				}
			}
		}
		if !found {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if err := r.encode(); err != nil {
		return err
	}
	work.Matching.Checkpoint, work.Matching.Digest = r.checkpoint, r.digest
	work.Matching.NoActionTail = witness
	if work.Matching.Batch != nil {
		priority := int64(cp.Allocation.HighestUndercommitted)
		work.MaxUndercommitted = &priority
	}
	work.Matches = nativeSourceKnownPlans(cp.Allocation.Plans)
	work.CommittedAgents = int32(len(cp.Allocation.Committed))
	return nil
}
