package retail

import "testing"

func TestSortReplayProjectionBindsPriorAndRemovedGoals(t *testing.T) {
	cp := ScheduleCheckpoint{Input: allocationFixture()}
	prev := AllocationPlan{GoalID: "high", SquadID: "s", Bids: []AllocationBid{{Value: 7}}}
	gone := AllocationPlan{GoalID: "gone"}
	prior := &Schedule{checkpoint: ScheduleCheckpoint{Allocation: Allocation{Plans: []AllocationPlan{gone, prev}, Committed: []Commitment{{GoalID: "gone"}, {GoalID: "high", AgentID: "a"}}}}}
	cp.Input.Previous = []AllocationPlan{prev}
	cp.Input.Initial = []Commitment{{GoalID: "high", AgentID: "a"}}
	s := &Schedule{checkpoint: cloneScheduleCheckpoint(cp)}
	allow := map[string]bool{"gone": true}
	if !s.RetainsLiveAllocation(prior, allow) || s.RetainsLiveAllocation(prior, nil) {
		t.Fatal("lost removal provenance")
	}
	s.checkpoint.Input.Initial[0].AgentID = "other"
	if s.RetainsLiveAllocation(prior, allow) {
		t.Fatal("accepted changed commitment")
	}
	s.checkpoint.Input.Initial[0].AgentID = "a"
	s.checkpoint.Input.Previous[0].Bids[0].Value++
	if s.RetainsLiveAllocation(prior, allow) {
		t.Fatal("altered nested bid")
	}
	s.checkpoint.Input.Initial = nil
	s.checkpoint.Input.Previous = []AllocationPlan{}
	empty := &Schedule{}
	if s.RetainsLiveAllocation(empty, nil) {
		t.Fatal("invented empty commitments")
	}
	s.checkpoint.Input.Initial = []Commitment{}
	if !s.RetainsLiveAllocation(empty, nil) {
		t.Fatal("rejected explicit empty predecessor")
	}
	if st := s.SortStart(); !st.Fresh || st.Singleton || st.Cities != 1 {
		t.Fatal("incorrect sort start", st)
	}
	s.checkpoint.Input.Squads[0].Agents = s.checkpoint.Input.Squads[0].Agents[:1]
	s.checkpoint.Serial = 1
	if st := s.SortStart(); st.Fresh || !st.Singleton || st.Agent.ID != "a" || st.SquadID != "s" {
		t.Fatal("incorrect active projection", st)
	}
}
