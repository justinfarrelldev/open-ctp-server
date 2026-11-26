package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Scheduler::GetValueUnsatisfiedGoals (scheduler.cpp1093) reads processed goals,
// not pending births. Goal::Is_Satisfied (Goal.cpp170) returns false immediately
// when its agent list is empty: unavailable force/priority is not read on that
// branch. A single owned target also makes GetHighestPriorityGoal independent
// of its unavailable numerical priority. The positive branch also joins a sole
// actual retained city commitment: Is_Satisfied reads STORED needed/attacking
// strength before the new BeginScheduler, not freshly reconstructed unit power.
// A fully validated retained Explore commitment leaves the DEFEND agent list
// empty even when the scheduler's global commitment count is positive.
// Multiple targets or unjoined/unknown commitment history remain unavailable.
// The caller validates the selected source definition and scheduler history;
// this numerical reader does not admit a callback, goal or command.
func nativeSourceOwnCityDefenseRisk(ctx context.Context, state State, actor string, slot NativeSourceSchedulerSlot, r *rules.RuntimeRules) (int64, *string, error) {
	if ctx == nil {
		return 0, nil, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return 0, nil, err
	}
	var target *NativeSourceGoal
	for n := range slot.Goals {
		goal := &slot.Goals[n]
		if goal.TypeID != "GOAL_DEFEND" {
			continue
		}
		if target != nil {
			return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		target = goal
	}
	if target == nil {
		return 0, nil, nil
	}
	work := slot.Work
	if target.TargetCityID == "" || target.Evaluation == nil || work == nil {
		return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	separateMoveCommitment := false
	if work.Matching != nil && work.Matching.Move != nil {
		// Goal::Is_Satisfied170 reads THIS goal's agents, not the scheduler's
		// global count. A completed Explore move does not garrison DEFEND.
		// Prove that distinction from the stored, fully bound allocation;
		// neither a Move marker nor current unit strength proves an empty list.
		player, known := playerByIDValue(state, actor)
		if !known || player.NativeIndex == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(state.NativeSourceTurn.Scheduler.Slots) || !reflect.DeepEqual(slot, state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]) {
			return 0, nil, ErrNativeSourceFrameUnavailable
		}
		// Motivation facts just admitted this slot. A borrowed Err above
		// can mutate other lanes, even when this selected slot is unchanged.
		if ctx != context.Background() {
			if err := validateNativeSourceSchedulerWork(state, r); err != nil {
				return 0, nil, err
			}
		}
		_, cp, err := nativeSourceRetainedMoveCommitment(ctx, state, actor, work, r)
		if err != nil {
			return 0, nil, err
		}
		if len(cp.Allocation.Committed) != 1 || work.CommittedAgents != 1 {
			return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		commitment := cp.Allocation.Committed[0]
		if commitment.GoalID == nativeSourceGoalAllocationID(*target) {
			return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		for _, input := range cp.Input.Goals {
			if input.ID != commitment.GoalID {
				continue
			}
			for _, goal := range slot.Goals {
				if nativeSourceGoalAllocationID(goal) == input.ID && goal.TypeID == input.TypeID && goal.Sequence == input.Sequence && goal.TypeID == "GOAL_EXPLORE" {
					separateMoveCommitment = true
				}
			}
		}
		if !separateMoveCommitment {
			return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if !separateMoveCommitment && (work.TotalAgents != 0 || work.CommittedAgents != 0 || len(work.Squads) != 0 || len(work.NewSquads) != 0 || len(work.Matches) != 0) {
		if work.TotalAgents != 1 || work.CommittedAgents != 1 || len(work.Squads) != 1 || len(work.Squads[0].Agents) != 1 || len(work.NewSquads) != 0 || work.Matching == nil || work.Matching.ClearOnly == nil || work.Matching.ClearOnly.ClearCallback == nil || target.Evaluation.City == nil || target.Evaluation.Needed == nil {
			return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		p := work.Matching.ClearOnly
		agent := work.Squads[0].Agents[0]
		goalID := nativeSourceGoalAllocationID(*target)
		if p.GoalID != goalID || p.CityID != target.TargetCityID || p.ArmyID != agent.ID || work.Squads[0].ID != agent.ID || agent.Dead {
			return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		schedule, err := nativeSourceMatchingSchedule(ctx, state, actor, work.Matching, r)
		if err != nil {
			return 0, nil, err
		}
		cp := schedule.Checkpoint()
		if len(cp.Allocation.Committed) != 1 || cp.Allocation.Committed[0].GoalID != goalID || cp.Allocation.Committed[0].AgentID != agent.ID {
			return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		// Source Goal.cpp170 uses the retained committed-agent cache. A new
		// year's map totals or current HP do NOT rewrite attacking strength.
		if retail.Satisfied(*target.Evaluation.Needed, agent.Strength, 1) {
			city, exists := cityByID(state, target.TargetCityID)
			army, known := armyByID(&state, agent.ID)
			if !exists || city.OwnerID != actor || !known || army.OwnerID != actor || len(army.UnitIDs) != 1 {
				return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
			}
			unit, known := unitByID(state, army.UnitIDs[0])
			if !known || unit.OwnerID != actor || unit.ArmyID != army.ID || unit.TransportID != "" || unit.InSpace {
				return 0, nil, ErrNativeSourceTurnCallbacksUnavailable
			}
			if unit.TileID == city.TileID {
				// Both GetValueUnsatisfiedGoals1093 and the FALSE selector1120
				// skip this satisfied, at-goal singleton: zero risk, NO target.
				return 0, nil, nil
			}
		}
	}
	value, err := SourceOwnedCityAnalysisValue(ctx, state, actor, target.TargetCityID, r)
	if err != nil {
		return 0, nil, err
	}
	cityID := target.TargetCityID
	return value, &cityID, nil
}
