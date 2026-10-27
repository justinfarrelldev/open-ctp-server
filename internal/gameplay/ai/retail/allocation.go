package retail

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type AllocationGoal struct {
	ID, TypeID                     string
	Sequence                       uint64 // persisted creation order, replacing pointer-address ties
	TypeOrder                      uint32 // original goal database ordinal, independent of strategy array order
	Priority                       Utility
	RequiredClass                  Class
	Needed                         Strength
	Invalid, Complete, Incremental bool
}
type AllocationAgent struct {
	ID                            string
	Class                         Class
	Strength                      Strength
	Executable, Dead, NeedsOrders bool
}
type AllocationSquad struct {
	ID     string
	Agents []AllocationAgent
}
type AllocationBid struct {
	GoalID, AgentID string
	Value           Utility
}
type Commitment struct{ GoalID, AgentID string }
type AllocationInput struct {
	Cities      int
	Budgets     []rules.OriginalAIGoalElement
	Goals       []AllocationGoal
	Squads      []AllocationSquad
	Bids        []AllocationBid
	Initial     []Commitment
	Previous    []AllocationPlan  // reconciled prior match list, including stable agent order
	ResetPrior  bool              // first turn of war or barbarian actor, as in Sort_Matches
	PriorDemand *AllocationDemand // nil after Prepare_Matches; carry within matching passes
}
type AllocationDemand struct {
	Priority Utility
	Needed   Strength
}

type AllocationPlan struct {
	GoalID, SquadID string
	Utility         Utility
	Bids            []AllocationBid
}
type Allocation struct {
	PrunedGoalIDs         []string
	Plans                 []AllocationPlan
	Committed             []Commitment
	ReleasedGoalID        string
	Needed                Strength
	HighestUndercommitted Utility
}
type bidPair struct{ goal, agent string }

// Allocate ports the allocation-only Match_Resources(false) path: prune,
// mean-sort matches, commit useful unused agents and release one highest-priority
// nonincremental undercommit. It does NOT execute army orders, generate targets,
// invent movement paths, or claim to implement Match_Resources(true)'s task and
// transport lifecycle. Every supplied fact must come from the authorized viewer.
// The input is immutable and the result owns all slices; no IO occurs here.
func Allocate(ctx context.Context, input AllocationInput) (Allocation, error) {
	if ctx == nil {
		return Allocation{}, fmt.Errorf("retail allocation requires context")
	}
	if err := ctx.Err(); err != nil {
		return Allocation{}, err
	}
	index, err := indexAllocation(ctx, input)
	if err != nil {
		return Allocation{}, err
	}
	selected, err := pruneAllocation(ctx, input)
	if err != nil {
		return Allocation{}, err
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
		goal := index.goals[previous.GoalID]
		if !eligible[goal.ID] || goal.RequiredClass&index.classes[previous.SquadID] != goal.RequiredClass {
			continue
		}
		plan := allocationPlan(goal, index.squads[previous.SquadID], previous.Bids, index)
		if len(plan.Bids) == 0 {
			continue
		} // invalid empty plans must never spin
		result.Plans = append(result.Plans, plan)
		retainedGoals[goal.ID] = true
	}
	for _, goal := range selected {
		if err := ctx.Err(); err != nil {
			return Allocation{}, err
		}
		// Prune_Goals adds fresh matches only when this goal has no references.
		if retainedGoals[goal.ID] {
			continue
		}
		for _, squad := range input.Squads {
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
	// Class changes/pruning remove old plans and release their references. Keep
	// prior commitments only if that exact goal/squad plan still exists.
	planExists := make(map[bidPair]bool, len(result.Plans))
	for _, plan := range result.Plans {
		planExists[bidPair{plan.GoalID, plan.SquadID}] = true
	}
	used := make(map[string]bool)
	have := make(map[string]Strength)
	counts := make(map[string]int)
	commit := func(c Commitment) error {
		strength, err := have[c.GoalID].Add(index.agents[c.AgentID].Strength)
		if err != nil {
			return err
		}
		have[c.GoalID] = strength
		counts[c.GoalID]++
		used[c.AgentID] = true
		result.Committed = append(result.Committed, c)
		return nil
	}
	resetPlans := make(map[bidPair]bool)
	for _, c := range input.Initial {
		if input.ResetPrior || index.agents[c.AgentID].NeedsOrders {
			resetPlans[bidPair{c.GoalID, index.squadOf[c.AgentID]}] = true
		}
	}
	for _, c := range input.Initial {
		agent := index.agents[c.AgentID]
		pair := bidPair{c.GoalID, index.squadOf[c.AgentID]}
		if agent.Dead || resetPlans[pair] || !eligible[c.GoalID] || !planExists[pair] {
			continue
		}
		if err := commit(c); err != nil {
			return Allocation{}, err
		}
	}
	for _, plan := range result.Plans {
		if err := ctx.Err(); err != nil {
			return Allocation{}, err
		}
		if len(result.Committed) >= index.alive {
			break
		}
		goal := index.goals[plan.GoalID]
		for _, bid := range plan.Bids {
			if Satisfied(goal.Needed, have[goal.ID], counts[goal.ID]) {
				break
			}
			agent := index.agents[bid.AgentID]
			if bid.Value <= BadUtility || used[agent.ID] || !agent.Executable {
				continue
			}
			deficit := goal.Needed.Subtract(have[goal.ID])
			if !deficit.valid() {
				return Allocation{}, fmt.Errorf("retail allocation deficit overflow")
			}
			if !Contributes(deficit, agent.Strength) {
				continue
			}
			if err := commit(Commitment{GoalID: goal.ID, AgentID: agent.ID}); err != nil {
				return Allocation{}, err
			}
		}
	}
	sort.SliceStable(selected, func(i, j int) bool { return selected[i].TypeOrder < selected[j].TypeOrder })
	highest := BadUtility
	for _, goal := range selected {
		if goal.Incremental || counts[goal.ID] == 0 || Satisfied(goal.Needed, have[goal.ID], counts[goal.ID]) || goal.Priority <= highest {
			continue
		}
		result.ReleasedGoalID = goal.ID
		highest = goal.Priority
	}
	if result.ReleasedGoalID != "" {
		if highest > result.HighestUndercommitted {
			result.HighestUndercommitted = highest
			result.Needed = index.goals[result.ReleasedGoalID].Needed.Subtract(have[result.ReleasedGoalID])
			if !result.Needed.valid() {
				return Allocation{}, fmt.Errorf("retail undercommit deficit overflow")
			}
		}
		retained := result.Committed[:0]
		for _, c := range result.Committed {
			if c.GoalID != result.ReleasedGoalID {
				retained = append(retained, c)
			}
		}
		result.Committed = retained
	}
	return result, nil
}

// allocationPlan keeps stable historical agent order on equal recomputed bids.
func allocationPlan(goal AllocationGoal, squad AllocationSquad, previous []AllocationBid, index allocationIndex) AllocationPlan {
	plan := AllocationPlan{GoalID: goal.ID, SquadID: squad.ID}
	seen := make(map[string]bool)
	values := make([]Utility, 0, len(squad.Agents))
	add := func(id string) {
		agent := index.agents[id]
		if agent.Dead || seen[id] {
			return
		}
		seen[id] = true
		value, ok := index.bids[bidPair{goal.ID, id}]
		if !ok {
			value = BadUtility
		}
		plan.Bids = append(plan.Bids, AllocationBid{GoalID: goal.ID, AgentID: id, Value: value})
		values = append(values, value)
	}
	for _, bid := range previous {
		add(bid.AgentID)
	}
	for _, agent := range squad.Agents {
		add(agent.ID)
	}
	var valid bool
	plan.Utility, valid = PlanUtility(values)
	if valid {
		sort.SliceStable(plan.Bids, func(i, j int) bool { return plan.Bids[i].Value > plan.Bids[j].Value })
	}
	return plan
}

type allocationIndex struct {
	squads  map[string]AllocationSquad
	goals   map[string]AllocationGoal
	agents  map[string]AllocationAgent
	squadOf map[string]string
	classes map[string]Class
	bids    map[bidPair]Utility
	alive   int
}

func indexAllocation(ctx context.Context, input AllocationInput) (allocationIndex, error) {
	index := allocationIndex{squads: make(map[string]AllocationSquad), goals: make(map[string]AllocationGoal), agents: make(map[string]AllocationAgent), squadOf: make(map[string]string), classes: make(map[string]Class), bids: make(map[bidPair]Utility)}
	if input.Cities < 0 {
		return index, fmt.Errorf("invalid city count")
	}
	if input.PriorDemand != nil && (!input.PriorDemand.Needed.valid() || input.PriorDemand.Priority < BadUtility || input.PriorDemand.Priority > MaxUtility) {
		return index, fmt.Errorf("invalid carried retail demand")
	}
	typeOrdinals := make(map[string]uint32)
	ordinalTypes := make(map[uint32]string)
	for _, goal := range input.Goals {
		if err := ctx.Err(); err != nil {
			return index, err
		}
		if strings.TrimSpace(goal.ID) == "" || strings.TrimSpace(goal.TypeID) == "" || !goal.Needed.valid() || goal.RequiredClass&^allClasses != 0 {
			return index, fmt.Errorf("invalid retail goal")
		}
		if _, ok := index.goals[goal.ID]; ok {
			return index, fmt.Errorf("duplicate retail goal %q", goal.ID)
		}
		key := strings.ToLower(goal.TypeID)
		if order, ok := typeOrdinals[key]; ok && order != goal.TypeOrder {
			return index, fmt.Errorf("inconsistent goal database ordinal")
		}
		if name, ok := ordinalTypes[goal.TypeOrder]; ok && name != key {
			return index, fmt.Errorf("duplicate goal database ordinal")
		}
		typeOrdinals[key] = goal.TypeOrder
		ordinalTypes[goal.TypeOrder] = key
		index.goals[goal.ID] = goal
	}
	for _, squad := range input.Squads {
		if err := ctx.Err(); err != nil {
			return index, err
		}
		if strings.TrimSpace(squad.ID) == "" {
			return index, fmt.Errorf("invalid retail squad")
		}
		if _, ok := index.classes[squad.ID]; ok {
			return index, fmt.Errorf("duplicate retail squad %q", squad.ID)
		}
		index.classes[squad.ID] = 0
		index.squads[squad.ID] = squad
		for _, agent := range squad.Agents {
			if err := ctx.Err(); err != nil {
				return index, err
			}
			if strings.TrimSpace(agent.ID) == "" || agent.Class&^allClasses != 0 || !agent.Strength.valid() || agent.Strength.Agents < 0 || agent.Strength.Transport < 0 || agent.Strength.Defenders < 0 || agent.Strength.RangedUnits < 0 || agent.Strength.Attack < 0 || agent.Strength.Defense < 0 || agent.Strength.Ranged < 0 {
				return index, fmt.Errorf("invalid retail agent")
			}
			if _, ok := index.agents[agent.ID]; ok {
				return index, fmt.Errorf("duplicate retail agent %q", agent.ID)
			}
			index.agents[agent.ID] = agent
			index.squadOf[agent.ID] = squad.ID
			if !agent.Dead {
				index.classes[squad.ID] |= agent.Class
				index.alive++
			}
		}
	}
	for _, bid := range input.Bids {
		if err := ctx.Err(); err != nil {
			return index, err
		}
		if _, ok := index.goals[bid.GoalID]; !ok {
			return index, fmt.Errorf("bid references missing goal")
		}
		if _, ok := index.agents[bid.AgentID]; !ok {
			return index, fmt.Errorf("bid references missing agent")
		}
		key := bidPair{bid.GoalID, bid.AgentID}
		if _, ok := index.bids[key]; ok {
			return index, fmt.Errorf("duplicate retail bid")
		}
		index.bids[key] = bid.Value
	}
	history := make(map[bidPair]bool)
	for _, plan := range input.Previous {
		if err := ctx.Err(); err != nil {
			return index, err
		}
		if _, ok := index.goals[plan.GoalID]; !ok {
			return index, fmt.Errorf("historical plan references missing goal")
		}
		if _, ok := index.squads[plan.SquadID]; !ok {
			return index, fmt.Errorf("historical plan references missing squad")
		}
		pair := bidPair{plan.GoalID, plan.SquadID}
		if history[pair] {
			return index, fmt.Errorf("duplicate historical plan")
		}
		history[pair] = true
		seen := make(map[string]bool)
		for _, bid := range plan.Bids {
			if bid.GoalID != plan.GoalID || index.squadOf[bid.AgentID] != plan.SquadID || seen[bid.AgentID] {
				return index, fmt.Errorf("invalid historical agent match")
			}
			seen[bid.AgentID] = true
		}
		for _, agent := range index.squads[plan.SquadID].Agents {
			if !agent.Dead && !seen[agent.ID] {
				return index, fmt.Errorf("historical plan is missing reconciled agent order")
			}
		}
	}
	used := make(map[string]bool)
	for _, c := range input.Initial {
		if err := ctx.Err(); err != nil {
			return index, err
		}
		if _, ok := index.goals[c.GoalID]; !ok {
			return index, fmt.Errorf("commitment references missing goal")
		}
		if _, ok := index.agents[c.AgentID]; !ok {
			return index, fmt.Errorf("commitment references missing agent")
		}
		if used[c.AgentID] {
			return index, fmt.Errorf("agent committed more than once")
		}
		if !history[bidPair{c.GoalID, index.squadOf[c.AgentID]}] {
			return index, fmt.Errorf("commitment has no historical plan")
		}
		used[c.AgentID] = true
	}
	return index, nil
}
func pruneAllocation(ctx context.Context, input AllocationInput) ([]AllocationGoal, error) {
	budgets := make(map[string]bool)
	var selected []AllocationGoal
	for _, budget := range input.Budgets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key := strings.ToLower(budget.GoalID)
		if key == "" || budgets[key] {
			return nil, fmt.Errorf("invalid/duplicate original goal budget")
		}
		budgets[key] = true
		maxEval, _, err := budget.Limits(input.Cities)
		if err != nil {
			return nil, err
		}
		var goals []AllocationGoal
		for _, goal := range input.Goals {
			if strings.EqualFold(goal.TypeID, budget.GoalID) && !goal.Invalid && !goal.Complete && goal.Priority != BadUtility {
				goals = append(goals, goal)
			}
		}
		sort.Slice(goals, func(i, j int) bool {
			if goals[i].Priority != goals[j].Priority {
				return goals[i].Priority > goals[j].Priority
			}
			if goals[i].Sequence != goals[j].Sequence {
				return goals[i].Sequence < goals[j].Sequence
			}
			return goals[i].ID < goals[j].ID
		})
		if maxEval <= 0 {
			continue
		}
		if len(goals) > maxEval {
			goals = goals[:maxEval]
		}
		selected = append(selected, goals...)
	}
	for _, goal := range input.Goals {
		if !budgets[strings.ToLower(goal.TypeID)] {
			return nil, fmt.Errorf("retail goal type has no strategy budget")
		}
	}
	return selected, nil
}
