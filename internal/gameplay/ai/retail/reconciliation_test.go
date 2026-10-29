package retail

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// Process_Squad_Changes removes dead armies/empty squads, reclassifies existing
// squads and appends newly observed owned armies. All counters must be derived
// from actual surviving commitments, not the source sint16 all-deaths decrement.
func TestReconcileScheduleDropsDeadAndRebuildsChangedAndNewSquadMatches(t *testing.T) {
	previous := newTestSchedule(t, completionFixture())
	before := previous.Checkpoint()
	current := completionFixture()
	current.Squads[0].Agents[0].Dead = true
	current.Squads[1].Agents[0].Class = ClassAttack | ClassTransport
	newcomer := current.Squads[1].Agents[0]
	newcomer.ID = "c"
	newcomer.Class = ClassAttack
	current.Squads = append(current.Squads, AllocationSquad{ID: "s-c", Agents: []AllocationAgent{newcomer}})
	current.Bids = append(current.Bids, AllocationBid{GoalID: "high", AgentID: "c", Value: 280}, AllocationBid{GoalID: "low", AgentID: "c", Value: 90})
	currentBefore := cloneAllocationInput(current)
	identity := scheduleIdentity()
	identity.Pass = 1
	next, err := ReconcileSchedule(context.Background(), previous, identity, current, nil)
	if err != nil {
		t.Fatal(err)
	}
	cp := next.Checkpoint()
	if len(cp.Input.Squads) != 2 || cp.Input.Squads[0].ID != "s-b" || cp.Input.Squads[1].ID != "s-c" || len(cp.Allocation.Plans) != 4 || len(cp.Allocation.Committed) != 0 || cp.Allocation.HighestUndercommitted != BadUtility {
		t.Fatalf("reconciled roster/matches=%+v", cp)
	}
	if !reflect.DeepEqual(previous.Checkpoint(), before) || !reflect.DeepEqual(current, currentBefore) {
		t.Fatal("reconciliation mutated prior persistent pass/current observation")
	}
}

// Source Add_New_Matches_For_Squad first-bad termination is distinct from the
// later Prune_Goals regeneration of selected goals without match references.
func TestReconcileScheduleNewSquadStopsTypeAtFirstBadBidWhileExistingMatchesRemain(t *testing.T) {
	previous := newTestSchedule(t, completionFixture())
	current := completionFixture()
	agent := current.Squads[0].Agents[0]
	agent.ID = "c"
	current.Squads = append(current.Squads, AllocationSquad{ID: "s-c", Agents: []AllocationAgent{agent}})
	current.Bids = append(current.Bids, AllocationBid{GoalID: "high", AgentID: "c", Value: BadUtility}, AllocationBid{GoalID: "low", AgentID: "c", Value: 999})
	identity := scheduleIdentity()
	identity.Pass = 1
	next, err := ReconcileSchedule(context.Background(), previous, identity, current, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range next.Checkpoint().Allocation.Plans {
		if plan.SquadID == "s-c" {
			t.Fatal("new squad ignored source per-type first-bad termination")
		}
	}
	// Prune_Goals rebuilds ALL squad matches if a selected goal has no surviving
	// references. The earlier squad-local stop must not suppress this later phase.
	current.Squads = current.Squads[2:]
	current.Bids = current.Bids[4:]
	next, err = ReconcileSchedule(context.Background(), previous, identity, current, nil)
	if err != nil {
		t.Fatal(err)
	}
	cp := next.Checkpoint()
	if len(cp.Allocation.Plans) != 1 || cp.Allocation.Plans[0].GoalID != "low" || cp.Allocation.Plans[0].SquadID != "s-c" {
		t.Fatalf("pruning failed to restore reference-free goal matches: %+v", cp.Allocation)
	}
}

// Matching-pass IDs are necessary because source phases can run more than one
// scheduler pass in the same actor turn. Same serial/goal/squad is NOT the same
// task across those passes. Zero pass preserves previously emitted v1 bytes.
func TestReconcileScheduleTaskIDsArePassBoundAndLegacyZeroPassOmitted(t *testing.T) {
	previous := newTestSchedule(t, allocationFixture())
	raw, hash, err := EncodeSchedule(previous)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"pass"`) {
		t.Fatal("legacy zero-pass identity changed canonical bytes")
	}
	if _, err := DecodeSchedule(context.Background(), raw, hash, scheduleIdentity()); err != nil {
		t.Fatal(err)
	}
	_, first := nextTask(t, previous)
	identity := scheduleIdentity()
	identity.Pass = 1
	next, err := ReconcileSchedule(context.Background(), previous, identity, allocationFixture(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, second := nextTask(t, next)
	if first.ID == second.ID {
		t.Fatal("distinct same-turn passes reused task identity")
	}
	raw, hash, err = EncodeSchedule(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeSchedule(context.Background(), raw, hash, identity)
	if err != nil || !reflect.DeepEqual(restored.Checkpoint(), next.Checkpoint()) {
		t.Fatal("new pass identity not restartable")
	}
}
func TestReconcileScheduleRejectsPendingForeignRegressedOrInjectedState(t *testing.T) {
	previous := newTestSchedule(t, allocationFixture())
	pending, _ := nextTask(t, previous)
	identity := scheduleIdentity()
	identity.Pass = 1
	if _, err := ReconcileSchedule(context.Background(), pending, identity, allocationFixture(), nil); err == nil {
		t.Fatal("reconciled roster over unresolved ordinary task")
	}
	if _, err := ReconcileSchedule(context.Background(), previous, scheduleIdentity(), allocationFixture(), nil); err == nil {
		t.Fatal("same pass reconciled/restarted with reused task IDs")
	}
	foreign := identity
	foreign.PlayerID = "foreign"
	if _, err := ReconcileSchedule(context.Background(), previous, foreign, allocationFixture(), nil); err == nil {
		t.Fatal("foreign actor rebound persistent squads")
	}
	injected := allocationFixture()
	injected.Initial = []Commitment{{GoalID: "high", AgentID: "a"}}
	if _, err := ReconcileSchedule(context.Background(), previous, identity, injected, nil); err == nil {
		t.Fatal("current observer frame injected unsupported commitments")
	}
}
func TestReconcileScheduleCountsOnlySurvivingCommittedArmies(t *testing.T) {
	previous, task := nextTask(t, newTestSchedule(t, completionFixture()))
	previous = applyOutcome(t, previous, ExecutionOutcome{TaskID: task.ID, Status: TaskInProgress})
	identity := scheduleIdentity()
	identity.Pass = 1
	for _, dead := range []string{"unused", "committed", "both"} {
		t.Run(dead, func(t *testing.T) {
			current := completionFixture()
			current.Squads[0].Agents[0].Dead = dead != "unused"
			current.Squads[1].Agents[0].Dead = dead != "committed"
			next, err := ReconcileSchedule(context.Background(), previous, identity, current, nil)
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if dead == "unused" {
				want = 1
			}
			cp := next.Checkpoint()
			if len(cp.Allocation.Committed) != want {
				t.Fatalf("dead=%s surviving commitments=%+v", dead, cp.Allocation.Committed)
			}
			if dead == "both" && (len(cp.Input.Squads) != 0 || len(cp.Allocation.Plans) != 0) {
				t.Fatal("empty dead squad references survived reconciliation")
			}
		})
	}
}

func TestReconcileScheduleKeepsOwnedCommitmentsAndHistoricalAgentTiesUntilOrdersReset(t *testing.T) {
	initial := allocationFixture()
	previous, task := nextTask(t, newTestSchedule(t, initial))
	previous = applyOutcome(t, previous, ExecutionOutcome{TaskID: task.ID, Status: TaskInProgress})
	current := allocationFixture()
	current.Squads[0].Agents[0], current.Squads[0].Agents[1] = current.Squads[0].Agents[1], current.Squads[0].Agents[0]
	current.Bids[1].Value = 100
	identity := scheduleIdentity()
	identity.Pass = 1
	next, err := ReconcileSchedule(context.Background(), previous, identity, current, nil)
	if err != nil {
		t.Fatal(err)
	}
	cp := next.Checkpoint()
	if !reflect.DeepEqual(cp.Allocation.Committed, []Commitment{{GoalID: "high", AgentID: "a"}, {GoalID: "high", AgentID: "b"}}) || cp.Allocation.Plans[0].Bids[0].AgentID != "a" || cp.Allocation.HighestUndercommitted != BadUtility {
		t.Fatalf("lost source commitment/tie/demand chronology: %+v", cp)
	}
	current.Squads[0].Agents[0].NeedsOrders = true
	next, err = ReconcileSchedule(context.Background(), previous, identity, current, nil)
	if err != nil || len(next.Checkpoint().Allocation.Committed) != 0 {
		t.Fatal("one committed army needing orders failed to release its whole match")
	}
}

func TestReconcileScheduleRemovesInvalidAndOnlyFlaggedCompletedGoals(t *testing.T) {
	current := completionFixture()
	previous := newTestSchedule(t, current)
	current.Goals[0].Complete = true
	identity := scheduleIdentity()
	identity.Pass = 1
	next, err := ReconcileSchedule(context.Background(), previous, identity, current, []string{"high"})
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Checkpoint().Input.Goals) != 1 || next.Checkpoint().Input.Goals[0].ID != "low" {
		t.Fatal("RemoveWhenComplete goal survived")
	}
	next, err = ReconcileSchedule(context.Background(), previous, identity, current, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Checkpoint().Input.Goals) != 2 || len(next.Checkpoint().Allocation.Plans) != 2 {
		t.Fatal("unflagged completed goal dropped or still matched")
	}
}
