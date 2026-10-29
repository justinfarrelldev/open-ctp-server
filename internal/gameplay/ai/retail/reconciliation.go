package retail

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// ReconcileSchedule ports the roster/match boundary, not target production or
// task bodies. Current must contain fresh authorized complete OWN squads and
// updated persistent goals/bids. RemoveWhenComplete is pinned goal-record data.
// Historical plans, commitments and demand may only come from previous, never
// from the new observation frame. Call only after resolving any pending task.
func ReconcileSchedule(ctx context.Context, previous *Schedule, identity ScheduleIdentity, current AllocationInput, removeWhenComplete []string) (*Schedule, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, err
	}
	if err := validateScheduleIdentity(identity); err != nil {
		return nil, err
	}
	if len(current.Previous) != 0 || len(current.Initial) != 0 || current.PriorDemand != nil {
		return nil, fmt.Errorf("fresh roster injected historical scheduler authority")
	}
	if _, err := indexAllocation(ctx, current); err != nil {
		return nil, err
	}
	var prior ScheduleCheckpoint
	var oldIndex allocationIndex
	var err error
	if previous != nil {
		prior = previous.Checkpoint()
		if err := validateScheduleCheckpoint(ctx, prior, prior.Identity); err != nil {
			return nil, err
		}
		old := prior.Identity
		if old.GameID != identity.GameID || old.PlayerID != identity.PlayerID || old.RulesVersion != identity.RulesVersion || old.RulesHash != identity.RulesHash || old.AIHash != identity.AIHash || identity.Turn < old.Turn || identity.Turn == old.Turn && identity.Pass <= old.Pass {
			return nil, fmt.Errorf("foreign/regressed scheduler reconciliation identity/pass")
		}
		if prior.Pending != nil {
			return nil, fmt.Errorf("resolve pending task before roster reconciliation")
		}
		oldIndex, err = indexAllocation(ctx, prior.Input)
		if err != nil {
			return nil, err
		}
	}
	next := cloneAllocationInput(current)
	goalByID := make(map[string]AllocationGoal, len(next.Goals))
	for _, goal := range next.Goals {
		goalByID[goal.ID] = goal
	}
	remove := make(map[string]bool, len(removeWhenComplete))
	for _, id := range removeWhenComplete {
		if _, ok := goalByID[id]; !ok || remove[id] {
			return nil, fmt.Errorf("invalid/duplicate RemoveWhenComplete goal")
		}
		remove[id] = true
	}
	goals := next.Goals[:0]
	for _, goal := range next.Goals {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if old, ok := oldIndex.goals[goal.ID]; ok {
			if !strings.EqualFold(old.TypeID, goal.TypeID) || old.TypeOrder != goal.TypeOrder {
				return nil, fmt.Errorf("persistent goal identity rebound to different type")
			}
			goal.Sequence = old.Sequence
		}
		if goal.Invalid || goal.Complete && remove[goal.ID] {
			delete(goalByID, goal.ID)
			continue
		}
		goals = append(goals, goal)
		goalByID[goal.ID] = goal
	}
	next.Goals = goals
	liveSquads := make(map[string]AllocationSquad, len(next.Squads))
	for _, squad := range next.Squads {
		agents := squad.Agents[:0]
		for _, agent := range squad.Agents {
			if !agent.Dead {
				agents = append(agents, agent)
			}
		}
		squad.Agents = agents
		if len(agents) > 0 {
			liveSquads[squad.ID] = squad
		}
	}
	next.Squads = make([]AllocationSquad, 0, len(liveSquads))
	for _, old := range prior.Input.Squads {
		if squad, ok := liveSquads[old.ID]; ok {
			next.Squads = append(next.Squads, squad)
			delete(liveSquads, old.ID)
		}
	}
	for _, squad := range current.Squads {
		if live, ok := liveSquads[squad.ID]; ok {
			next.Squads = append(next.Squads, live)
			delete(liveSquads, squad.ID)
		}
	}
	// First derive the surviving typed references, then remove facts that only
	// concerned erased goals/dead armies. No signed all-deaths decrement exists.
	validAgents := make(map[string]bool)
	for _, squad := range next.Squads {
		for _, agent := range squad.Agents {
			validAgents[agent.ID] = true
		}
	}
	bids := next.Bids[:0]
	for _, bid := range next.Bids {
		if _, ok := goalByID[bid.GoalID]; ok && validAgents[bid.AgentID] {
			bids = append(bids, bid)
		}
	}
	next.Bids = bids
	index, err := indexAllocation(ctx, next)
	if err != nil {
		return nil, err
	}
	changed := make(map[string]bool)
	for _, squad := range next.Squads {
		_, existed := oldIndex.squads[squad.ID]
		changed[squad.ID] = !existed || oldIndex.classes[squad.ID] != index.classes[squad.ID]
	}
	for _, plan := range prior.Allocation.Plans {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		goal, exists := goalByID[plan.GoalID]
		if !exists {
			continue
		}
		if _, exists := index.squads[plan.SquadID]; !exists || changed[plan.SquadID] || goal.RequiredClass&index.classes[plan.SquadID] != goal.RequiredClass {
			continue
		}
		historical := make([]AllocationBid, 0, len(plan.Bids))
		for _, bid := range plan.Bids {
			if index.squadOf[bid.AgentID] == plan.SquadID {
				historical = append(historical, bid)
			}
		}
		next.Previous = append(next.Previous, allocationPlan(goal, index.squads[plan.SquadID], historical, index))
	}
	// Process_Squad_Changes visits changed existing squads before new squads,
	// using prior per-type priority order/evaluated limits. Source stops that type
	// at its first unbiddable goal, not after trying all later lower priorities.
	oldEligible := make(map[string]bool)
	for _, id := range prior.Allocation.PrunedGoalIDs {
		oldEligible[id] = true
	}
	oldGoals := make([]AllocationGoal, 0, len(oldEligible))
	for _, goal := range prior.Input.Goals {
		if oldEligible[goal.ID] {
			oldGoals = append(oldGoals, goal)
		}
	}
	sort.SliceStable(oldGoals, func(i, j int) bool {
		a, b := oldGoals[i], oldGoals[j]
		if a.TypeOrder != b.TypeOrder {
			return a.TypeOrder < b.TypeOrder
		}
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		return a.Sequence < b.Sequence
	})
	for _, squad := range next.Squads {
		if !changed[squad.ID] {
			continue
		}
		blocked := make(map[string]bool)
		for _, old := range oldGoals {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			goal, exists := goalByID[old.ID]
			kind := strings.ToLower(old.TypeID)
			if !exists || goal.Complete || blocked[kind] || goal.RequiredClass&index.classes[squad.ID] != goal.RequiredClass {
				continue
			}
			plan := allocationPlan(goal, squad, nil, index)
			if plan.Utility <= BadUtility {
				blocked[kind] = true
				continue
			}
			next.Previous = append(next.Previous, plan)
		}
	}
	pairs := make(map[bidPair]bool)
	for _, plan := range next.Previous {
		pairs[bidPairForPlan(plan)] = true
	}
	for _, commitment := range prior.Allocation.Committed {
		squad := index.squadOf[commitment.AgentID]
		if squad == "" || squad != oldIndex.squadOf[commitment.AgentID] || changed[squad] || !pairs[bidPair{commitment.GoalID, squad}] {
			continue
		}
		next.Initial = append(next.Initial, commitment)
	}
	// Process_Goal_Changes starts a fresh undercommit assessment; old demand must
	// be read by earlier source governor phases before this explicit boundary.
	return NewSchedule(ctx, identity, next)
}
