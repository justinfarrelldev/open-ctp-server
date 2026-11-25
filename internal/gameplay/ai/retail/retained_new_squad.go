package retail

import (
	"context"
	"fmt"
	"sort"
)

// RetainedNewSquadGoals is the old pruned goal order visited by
// Scheduler::Add_New_Matches_For_Squad. The caller stops each type on BAD.
func RetainedNewSquadGoals(cp ScheduleCheckpoint, class Class) []AllocationGoal {
	pruned := make(map[string]bool, len(cp.Allocation.PrunedGoalIDs))
	for _, id := range cp.Allocation.PrunedGoalIDs {
		pruned[id] = true
	}
	var goals []AllocationGoal
	for _, goal := range cp.Input.Goals {
		if pruned[goal.ID] && !goal.Invalid && goal.RequiredClass&class == goal.RequiredClass {
			goals = append(goals, goal)
		}
	}
	sort.SliceStable(goals, func(i, j int) bool {
		a, b := goals[i], goals[j]
		if a.TypeOrder != b.TypeOrder {
			return a.TypeOrder < b.TypeOrder
		}
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		return a.Sequence < b.Sequence
	})
	return goals
}

// ResumeRetainedCycleWithNewSquad joins the one newly classified singleton.
// Existing plans are untouched. Add_New_Matches_For_Squad passes end() to
// Add_New_Match_For_Goal_And_Squad, so new plans append, even at higher utility.
func ResumeRetainedCycleWithNewSquad(ctx context.Context, previous *Schedule, identity ScheduleIdentity, squad AllocationSquad, bids []AllocationBid, fresh AllocationStrength) (*Schedule, error) {
	next, err := ResumeRetainedCycle(ctx, previous, identity, nil)
	if err != nil {
		return nil, err
	}
	if len(squad.Agents) != 1 || squad.Agents[0].ID != squad.ID || !squad.Agents[0].Executable || squad.Agents[0].Dead || !squad.Agents[0].NeedsOrders || squad.Agents[0].Strength != (Strength{}) || fresh.AgentID != squad.ID {
		return nil, fmt.Errorf("expected newly classified singleton and its fresh strength")
	}
	cp := next.Checkpoint()
	agent := squad.Agents[0]
	cp.Input.Squads = append(cp.Input.Squads, AllocationSquad{ID: squad.ID, Agents: []AllocationAgent{agent}})
	cp.Input.Bids = append(cp.Input.Bids, bids...)
	cp.Input.FreshStrengths = append(cp.Input.FreshStrengths, fresh)
	index, err := indexAllocation(ctx, cp.Input)
	if err != nil {
		return nil, err
	}
	blockedType := ""
	used := 0
	for _, goal := range RetainedNewSquadGoals(cp, agent.Class) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if goal.TypeID == blockedType {
			continue
		}
		if used == len(bids) || bids[used].GoalID != goal.ID || bids[used].AgentID != agent.ID {
			return nil, fmt.Errorf("missing/out-of-order retained new squad bid")
		}
		used++
		plan := allocationPlan(goal, squad, nil, index)
		if plan.Utility <= BadUtility {
			blockedType = goal.TypeID
			continue
		}
		cp.Allocation.Plans = append(cp.Allocation.Plans, plan)
	}
	if used != len(bids) {
		return nil, fmt.Errorf("extra retained new squad bid")
	}
	if err := validateScheduleCheckpoint(ctx, cp, identity); err != nil {
		return nil, err
	}
	return &Schedule{checkpoint: cp}, nil
}
