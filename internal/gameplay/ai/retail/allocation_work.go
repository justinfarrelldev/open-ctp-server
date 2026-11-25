package retail

import (
	"context"
	"fmt"
	"sort"
)

// allocationWork owns the mutable working set for one immutable transition.
// The allocation-only and resumable execution paths share these operations so
// commitment, satisfaction and demand semantics cannot drift between them.
type allocationWork struct {
	index  allocationIndex
	result Allocation
	used   map[string]bool
	have   map[string]Strength
	counts map[string]int
}

func newAllocationWork(index allocationIndex, result Allocation) (*allocationWork, error) {
	w := &allocationWork{index: index, result: result, used: make(map[string]bool), have: make(map[string]Strength), counts: make(map[string]int)}
	// Rehydrate only computations that actually happened in this pass. The
	// input's original caches stay immutable for restart and before/after proof.
	for _, write := range result.StrengthWrites {
		agent, known := index.agents[write.AgentID]
		fresh, supplied := index.fresh[write.AgentID]
		if _, goalKnown := index.goals[write.GoalID]; !goalKnown || !known || !supplied || agent.Strength != write.Before || fresh != write.After {
			return nil, fmt.Errorf("inconsistent source commit strength writer")
		}
		agent.Strength = write.After
		index.agents[write.AgentID] = agent
	}
	for _, c := range result.Committed {
		agent, ok := index.agents[c.AgentID]
		if !ok || w.used[c.AgentID] {
			return nil, fmt.Errorf("invalid/duplicate working commitment")
		}
		if _, ok := index.goals[c.GoalID]; !ok {
			return nil, fmt.Errorf("working commitment has no goal")
		}
		strength, err := w.have[c.GoalID].Add(agent.Strength)
		if err != nil {
			return nil, err
		}
		w.have[c.GoalID] = strength
		w.counts[c.GoalID]++
		w.used[c.AgentID] = true
	}
	return w, nil
}
func (w *allocationWork) commit(c Commitment) error {
	if w.used[c.AgentID] {
		return fmt.Errorf("army is already committed")
	}
	strength, err := w.have[c.GoalID].Add(w.index.agents[c.AgentID].Strength)
	if err != nil {
		return err
	}
	w.have[c.GoalID] = strength
	w.counts[c.GoalID]++
	w.used[c.AgentID] = true
	w.result.Committed = append(w.result.Committed, c)
	return nil
}
func (w *allocationWork) commitPlan(ctx context.Context, plan AllocationPlan) error {
	goal := w.index.goals[plan.GoalID]
	if goal.Complete || goal.Invalid {
		return nil
	}
	for _, bid := range plan.Bids {
		if err := ctx.Err(); err != nil {
			return err
		}
		if Satisfied(goal.Needed, w.have[goal.ID], w.counts[goal.ID]) {
			break
		}
		agent := w.index.agents[bid.AgentID]
		if bid.Value <= BadUtility || w.used[agent.ID] || !agent.Executable || agent.Dead {
			continue
		}
		if fresh, supplied := w.index.fresh[agent.ID]; supplied {
			w.result.StrengthWrites = append(w.result.StrengthWrites, AllocationStrengthWrite{GoalID: goal.ID, AgentID: agent.ID, Before: agent.Strength, After: fresh})
			agent.Strength = fresh
			w.index.agents[agent.ID] = agent
		}
		deficit := goal.Needed.Subtract(w.have[goal.ID])
		if !deficit.valid() {
			return fmt.Errorf("retail allocation deficit overflow")
		}
		if !Contributes(deficit, agent.Strength) {
			continue
		}
		if err := w.commit(Commitment{GoalID: goal.ID, AgentID: agent.ID}); err != nil {
			return err
		}
	}
	return nil
}
func (w *allocationWork) rollback(goalID string, recordDemand bool) error {
	goal := w.index.goals[goalID]
	if recordDemand && goal.Priority > w.result.HighestUndercommitted {
		deficit := goal.Needed.Subtract(w.have[goalID])
		if !deficit.valid() {
			return fmt.Errorf("retail undercommit deficit overflow")
		}
		w.result.Needed = deficit
		w.result.HighestUndercommitted = goal.Priority
	}
	retained := w.result.Committed[:0]
	for _, c := range w.result.Committed {
		if c.GoalID == goalID {
			delete(w.used, c.AgentID)
		} else {
			retained = append(retained, c)
		}
	}
	w.result.Committed = retained
	w.have[goalID] = Strength{}
	w.counts[goalID] = 0
	return nil
}
func (w *allocationWork) finish(selected []AllocationGoal) error {
	// selected is a private preparation slice, never caller-owned goal storage.
	sort.SliceStable(selected, func(i, j int) bool { return selected[i].TypeOrder < selected[j].TypeOrder })
	highest := BadUtility
	id := ""
	for _, goal := range selected {
		if goal.Incremental || w.counts[goal.ID] == 0 || Satisfied(goal.Needed, w.have[goal.ID], w.counts[goal.ID]) || goal.Priority <= highest {
			continue
		}
		id = goal.ID
		highest = goal.Priority
	}
	if id != "" {
		w.result.ReleasedGoalID = id
		return w.rollback(id, true)
	}
	return nil
}

func prepareAllocation(ctx context.Context, input AllocationInput) (*allocationWork, []AllocationGoal, error) {
	if ctx == nil {
		return nil, nil, fmt.Errorf("retail allocation requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	index, err := indexAllocation(ctx, input)
	if err != nil {
		return nil, nil, err
	}
	selected, err := pruneAllocation(ctx, input)
	if err != nil {
		return nil, nil, err
	}
	result := Allocation{HighestUndercommitted: BadUtility}
	if input.PriorDemand != nil {
		result.HighestUndercommitted = input.PriorDemand.Priority
		result.Needed = input.PriorDemand.Needed
	}
	eligible := make(map[string]bool, len(selected))
	for _, goal := range selected {
		result.PrunedGoalIDs = append(result.PrunedGoalIDs, goal.ID)
		eligible[goal.ID] = true
	}
	retainedGoals := make(map[string]bool)
	for _, previous := range input.Previous {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		goal := index.goals[previous.GoalID]
		if !eligible[goal.ID] || goal.RequiredClass&index.classes[previous.SquadID] != goal.RequiredClass {
			continue
		}
		plan := allocationPlan(goal, index.squads[previous.SquadID], previous.Bids, index)
		if len(plan.Bids) == 0 {
			continue
		}
		result.Plans = append(result.Plans, plan)
		retainedGoals[goal.ID] = true
	}
	for _, goal := range selected {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if retainedGoals[goal.ID] {
			continue
		}
		for _, squad := range input.Squads {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			if goal.RequiredClass&index.classes[squad.ID] != goal.RequiredClass {
				continue
			}
			plan := allocationPlan(goal, squad, nil, index)
			if plan.Utility > BadUtility {
				result.Plans = append(result.Plans, plan)
			}
		}
	}
	sort.SliceStable(result.Plans, func(i, j int) bool { return result.Plans[i].Utility > result.Plans[j].Utility })
	planExists := make(map[bidPair]bool, len(result.Plans))
	for _, plan := range result.Plans {
		planExists[bidPair{plan.GoalID, plan.SquadID}] = true
	}
	reset := make(map[bidPair]bool)
	for _, c := range input.Initial {
		if input.ResetPrior || index.agents[c.AgentID].NeedsOrders {
			reset[bidPair{c.GoalID, index.squadOf[c.AgentID]}] = true
		}
	}
	w, err := newAllocationWork(index, result)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range input.Initial {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		pair := bidPair{c.GoalID, index.squadOf[c.AgentID]}
		if index.agents[c.AgentID].Dead || reset[pair] || !eligible[c.GoalID] || !planExists[pair] {
			continue
		}
		if err := w.commit(c); err != nil {
			return nil, nil, err
		}
	}
	return w, selected, nil
}
