package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
)

// Actual Get_Invalid/Remove_Goal -> Remove_Matches_For_Goal1854 rolls back
// committed agents and deletes only that goal's plan references. History stays
// immutable; this receipt never authorizes a callback or an ordinary command.
type NativeSourceGoalRemoval struct {
	GoalID         string                        `json:"goal_id"`
	Callback       NativeSourceCallbackReference `json:"callback"`
	PreviousDigest string                        `json:"previous_digest"`
}

func (p *NativeSourceGoalRemoval) UnmarshalJSON(raw []byte) error {
	return decodePhysicalOrderObject(raw, map[string]any{"goal_id": &p.GoalID, "callback": &p.Callback, "previous_digest": &p.PreviousDigest})
}
func nativeSourceGoalRemovalSet(state State, actor string, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) (map[string]bool, error) {
	out := map[string]bool{}
	if w.Matching == nil {
		return out, nil
	}
	if len(w.GoalRemovals) > maxNativeSourceGoals {
		return nil, ErrNativeSourceFrameUnavailable
	}
	for _, entry := range w.GoalRemovals {
		if err := validateNativeSchedulerDataReference(state, entry.Callback, actor, r); err != nil {
			return nil, err
		}
		if !physicalBodyToken(entry.GoalID) || entry.PreviousDigest == "" {
			return nil, ErrNativeSourceFrameUnavailable
		}
		if entry.PreviousDigest != w.Matching.Digest {
			continue
		}
		if out[entry.GoalID] || entry.Callback.FrameGeneration <= w.Matching.Callback.FrameGeneration {
			return nil, ErrNativeSourceFrameUnavailable
		}
		out[entry.GoalID] = true
	}
	return out, nil
}
func (s *nativeSourceResolutionSession) removeNativeSourceInvalidGoal(ref NativeSourceCallbackReference, w *NativeSourceSchedulerWork, goal NativeSourceGoal) error {
	if !s.processing || w == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginScheduler, s.actor); err != nil {
		return err
	}
	if w.Matching == nil {
		return nil
	}
	id := nativeSourceGoalAllocationID(goal)
	affected := false
	for _, plan := range w.Matches {
		if plan.GoalID == id {
			affected = true
			break
		}
	}
	if !affected {
		return nil
	}
	if len(w.GoalRemovals) >= maxNativeSourceGoals {
		return ErrNativeSourceFrameUnavailable
	}
	for _, old := range w.GoalRemovals {
		if old.GoalID == id && old.PreviousDigest == w.Matching.Digest {
			return ErrNativeSourceFrameUnavailable
		}
	}
	receipt := NativeSourceGoalRemoval{GoalID: id, Callback: ref, PreviousDigest: w.Matching.Digest}
	if w.Matching.Human {
		// The same Begin's Sort consumes this removal and publishes the
		// projected plans together. Readers during this private trial still
		// validate the last complete Matching projection.
		w.GoalRemovals = append(w.GoalRemovals, receipt)
		return nil
	}
	schedule, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, w.Matching, s.runtime)
	if err != nil {
		return err
	}
	kept := w.Matches[:0]
	for _, plan := range w.Matches {
		if plan.GoalID != id {
			kept = append(kept, plan)
		}
	}
	w.Matches = kept
	for _, entry := range schedule.Checkpoint().Allocation.Committed {
		if entry.GoalID == id {
			if w.CommittedAgents < 1 {
				return ErrNativeSourceFrameUnavailable
			}
			w.CommittedAgents--
		}
	}
	w.GoalRemovals = append(w.GoalRemovals, receipt)
	return nil
}
func nativeSourceSortedGoalRemovalProjection(w *NativeSourceSchedulerWork, p *NativeSourceMatchSort, previous *NativeSourceMatchingPass, cp, prior retail.ScheduleCheckpoint) bool {
	live := map[string]bool{}
	for _, goal := range cp.Input.Goals {
		live[goal.ID] = true
	}
	removed := map[string]bool{}
	for _, entry := range w.GoalRemovals {
		if entry.PreviousDigest == previous.Digest && entry.Callback == p.Callback {
			removed[entry.GoalID] = true
		}
	}
	plans := []retail.AllocationPlan{}
	for _, plan := range prior.Allocation.Plans {
		if live[plan.GoalID] {
			plans = append(plans, plan)
		} else if !removed[plan.GoalID] {
			return false
		}
	}
	committed := []retail.Commitment{}
	for _, entry := range prior.Allocation.Committed {
		if live[entry.GoalID] {
			committed = append(committed, entry)
		} else if !removed[entry.GoalID] {
			return false
		}
	}
	return reflect.DeepEqual(cp.Input.Initial, committed) && reflect.DeepEqual(cp.Input.Previous, plans)
}

func nativeSourceLiveGoalCommitments(goals []NativeSourceGoal, prior []retail.Commitment) []retail.Commitment {
	live := map[string]bool{}
	for _, g := range goals {
		live[nativeSourceGoalAllocationID(g)] = true
	}
	out := []retail.Commitment{}
	for _, p := range prior {
		if live[p.GoalID] {
			out = append(out, p)
		}
	}
	return out
}
