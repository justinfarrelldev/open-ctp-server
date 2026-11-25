package retail

import (
	"context"
	"fmt"
)

// ResumeRetainedCycle starts the next SAME-turn Match_Resources traversal.
// It does not run Process_Goal_Changes, prune, bid, sort or reset commitments.
// Removed squads must be independently proven actual deaths by the caller;
// no supplied roster, plan, demand or completion observation is accepted here.
// The caller must retain and replay the predecessor checkpoint as the link.
func ResumeRetainedCycle(ctx context.Context, previous *Schedule, identity ScheduleIdentity, removedSquadIDs []string) (*Schedule, error) {
	if err := scheduleContext(ctx); err != nil {
		return nil, err
	}
	if previous == nil {
		return nil, fmt.Errorf("retained cycle has no predecessor")
	}
	cp := previous.Checkpoint()
	if err := validateScheduleCheckpoint(ctx, cp, cp.Identity); err != nil {
		return nil, err
	}
	old := cp.Identity
	expected := old
	expected.Pass = identity.Pass
	if identity != expected || identity.Pass <= old.Pass || !cp.Done || cp.Pending != nil {
		return nil, fmt.Errorf("retained cycle identity or predecessor mismatch")
	}
	index, err := indexAllocation(ctx, cp.Input)
	if err != nil {
		return nil, err
	}
	removed := map[string]bool{}
	for _, id := range removedSquadIDs {
		if _, ok := index.squads[id]; !ok || removed[id] {
			return nil, fmt.Errorf("unknown/duplicate removed squad")
		}
		removed[id] = true
	}
	deadAgents := map[string]bool{}
	squads := cp.Input.Squads[:0]
	for _, squad := range cp.Input.Squads {
		if removed[squad.ID] {
			for _, a := range squad.Agents {
				deadAgents[a.ID] = true
			}
			continue
		}
		squads = append(squads, squad)
	}
	cp.Input.Squads = squads
	bids := cp.Input.Bids[:0]
	for _, bid := range cp.Input.Bids {
		if !deadAgents[bid.AgentID] {
			bids = append(bids, bid)
		}
	}
	cp.Input.Bids = bids
	fresh := cp.Input.FreshStrengths[:0]
	for _, s := range cp.Input.FreshStrengths {
		if !deadAgents[s.AgentID] {
			fresh = append(fresh, s)
		}
	}
	cp.Input.FreshStrengths = fresh
	plans := cp.Allocation.Plans[:0]
	for _, p := range cp.Allocation.Plans {
		if !removed[p.SquadID] {
			plans = append(plans, p)
		}
	}
	cp.Allocation.Plans = plans
	commitments := cp.Allocation.Committed[:0]
	for _, c := range cp.Allocation.Committed {
		if !deadAgents[c.AgentID] {
			commitments = append(commitments, c)
		}
	}
	cp.Allocation.Committed = commitments
	writes := cp.Allocation.StrengthWrites[:0]
	for _, w := range cp.Allocation.StrengthWrites {
		if !deadAgents[w.AgentID] {
			writes = append(writes, w)
		}
	}
	cp.Allocation.StrengthWrites = writes
	// These are preparation-only inputs. Keep no dangling dead references;
	// their effects already reside in Allocation, never replay preparation.
	cp.Input.Previous = nil
	cp.Input.Initial = nil
	cp.Input.PriorDemand = nil
	// Resolve records TaskComplete locally. CTPGoal::Get_Totally_Complete is a
	// fresh Execute_Task getter, not a persistent pre-commit exclusion flag.
	for i := range cp.Input.Goals {
		cp.Input.Goals[i].Complete = false
	}
	cp.Identity = identity
	cp.Cursor = 0
	cp.Serial = 0
	cp.Pending = nil
	cp.LastReceipt = nil
	cp.Done = false
	// ReleasedGoalID describes the preceding traversal's Free_Undercommitted
	// result; demand/priority persist, and this traversal computes its own result.
	cp.Allocation.ReleasedGoalID = ""
	if err := validateScheduleCheckpoint(ctx, cp, identity); err != nil {
		return nil, err
	}
	return &Schedule{checkpoint: cp}, nil
}
