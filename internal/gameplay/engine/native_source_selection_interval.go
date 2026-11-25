package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// A sorted numerical checkpoint can use a bound as a decision witness, never
// as exact source priority. With one real squad, require the chosen worst-case
// bid to beat every competing bid's best completion. Other observer decisions
// remain explicitly estimated and fixed by their disclosed planning policy.
func nativeSourceProveSelectionIntervals(goals []NativeSourceGoal, cp retail.ScheduleCheckpoint, task *retail.ExecutionTask) error {
	ranges := map[string]NativeSourcePriorityBounds{}
	for _, goal := range goals {
		if e := goal.Evaluation; e != nil && e.PriorityBounds != nil && e.SettlementDecision == nil && e.CityDecision == nil {
			ranges[nativeSourceGoalAllocationID(goal)] = *e.PriorityBounds
		}
	}
	if len(ranges) == 0 {
		return nil
	}
	if task == nil || len(cp.Input.Squads) != 1 || len(task.AgentIDs) != 1 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	selected := retail.BadUtility
	for _, plan := range cp.Allocation.Plans {
		if plan.GoalID == task.GoalID && plan.SquadID == task.SquadID {
			selected = plan.Utility
		}
	}
	if selected <= retail.BadUtility {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, bid := range cp.Input.Bids {
		if bid.GoalID == task.GoalID && bid.AgentID == task.AgentIDs[0] {
			continue
		}
		upper := int64(bid.Value)
		if bound, known := ranges[bid.GoalID]; known {
			if bound.Min > bound.Max || bid.Value == retail.BadUtility {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			delta := bound.Max - bound.Min
			if delta > int64(retail.MaxUtility)-upper {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			upper += delta + 1
		}
		if upper >= int64(selected) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}
