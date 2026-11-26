package retail

import "reflect"

// SortStart contains the scalar facts read on entry to a retained singleton
// sort. It does not establish chronology, callback ownership or live identity.
type SortStart struct {
	Fresh, Singleton bool
	Cities           int
	SquadID          string
	Agent            AllocationAgent
}

func (s *Schedule) SortStart() SortStart {
	if s == nil {
		return SortStart{}
	}
	cp := &s.checkpoint
	st := SortStart{Fresh: !cp.Done && cp.Pending == nil && cp.Serial == 0 && cp.LastReceipt == nil && len(cp.Input.Initial) <= 1 && len(cp.Allocation.Committed) == 0 && len(cp.Allocation.StrengthWrites) == 0, Cities: cp.Input.Cities}
	if len(cp.Input.Squads) == 1 && len(cp.Input.Squads[0].Agents) == 1 {
		st.Singleton = true
		st.SquadID = cp.Input.Squads[0].ID
		st.Agent = cp.Input.Squads[0].Agents[0]
	}
	return st
}

// RetainsLiveAllocation checks that this Sort starts with the exact ordered
// subsequences from prior. Missing goals need a separately witnessed removal.
// No writable part of either immutable graph leaves the retail package.
func (s *Schedule) RetainsLiveAllocation(prior *Schedule, removed map[string]bool) bool {
	if s == nil || prior == nil {
		return false
	}
	input, old := &s.checkpoint.Input, &prior.checkpoint.Allocation
	// Filtering yields known-empty arrays, never a missing predecessor.
	if input.Initial == nil || input.Previous == nil {
		return false
	}
	if len(old.Plans) == 0 && len(old.Committed) == 0 {
		return len(input.Initial) == 0 && len(input.Previous) == 0
	}
	live := make(map[string]bool, len(input.Goals))
	for _, goal := range input.Goals {
		live[goal.ID] = true
	}
	plans := 0
	for _, p := range old.Plans {
		if live[p.GoalID] {
			if plans >= len(input.Previous) || !reflect.DeepEqual(input.Previous[plans], p) {
				return false
			}
			plans++
		} else if !removed[p.GoalID] {
			return false
		}
	}
	committed := 0
	for _, c := range old.Committed {
		if live[c.GoalID] {
			if committed >= len(input.Initial) || input.Initial[committed] != c {
				return false
			}
			committed++
		} else if !removed[c.GoalID] {
			return false
		}
	}
	return plans == len(input.Previous) && committed == len(input.Initial)
}
