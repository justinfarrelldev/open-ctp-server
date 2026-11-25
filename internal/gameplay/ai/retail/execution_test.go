package retail

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func scheduleIdentity() ScheduleIdentity {
	return ScheduleIdentity{GameID: 7, PlayerID: "a", Turn: 12, RulesVersion: "test-rules-v1", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64)}
}
func newTestSchedule(t *testing.T, input AllocationInput) *Schedule {
	t.Helper()
	s, err := NewSchedule(context.Background(), scheduleIdentity(), input)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func nextTask(t *testing.T, s *Schedule) (*Schedule, *ExecutionTask) {
	t.Helper()
	next, task, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return next, task
}
func applyOutcome(t *testing.T, s *Schedule, out ExecutionOutcome) *Schedule {
	t.Helper()
	next, err := s.Resolve(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	return next
}

// Purpose: Match_Resources commits one plan and executes before considering the
// next. A failed high match releases armies for a lower match IN THE SAME PASS;
// allocating the entire pass before execution is observably wrong. No RNG here.
// Source: Scheduler::Match_Resources, Rollback_Matches_For_Goal.
func TestScheduleFailureReleasesForLaterPlan(t *testing.T) {
	s := newTestSchedule(t, allocationFixture())
	before := s.Checkpoint()
	running, task := nextTask(t, s)
	if task == nil || task.GoalID != "high" || !reflect.DeepEqual(task.AgentIDs, []string{"a", "b"}) || !task.Satisfied {
		t.Fatalf("first task=%+v", task)
	}
	if !reflect.DeepEqual(s.Checkpoint(), before) {
		t.Fatal("Next mutated prior immutable checkpoint")
	}
	failed := applyOutcome(t, running, ExecutionOutcome{TaskID: task.ID, Status: TaskFailed})
	checkpoint := failed.Checkpoint()
	if len(checkpoint.Allocation.Committed) != 0 || checkpoint.Allocation.HighestUndercommitted != 1000 || checkpoint.Allocation.Needed.Attack != 0 || checkpoint.Allocation.Needed.Agents != -1 {
		t.Fatalf("failure rollback=%+v", checkpoint)
	}
	running, task = nextTask(t, failed)
	if task == nil || task.GoalID != "low" || !reflect.DeepEqual(task.AgentIDs, []string{"a"}) {
		t.Fatalf("later task=%+v", task)
	}
	running = applyOutcome(t, running, ExecutionOutcome{TaskID: task.ID, Status: TaskInProgress, Agents: []AgentExecution{{AgentID: "a", Executable: false}}})
	done, task := nextTask(t, running)
	if task != nil || !done.Checkpoint().Done || !reflect.DeepEqual(done.Checkpoint().Allocation.Committed, []Commitment{{GoalID: "low", AgentID: "a"}}) {
		t.Fatalf("finish=%+v task=%+v", done.Checkpoint(), task)
	}
}

func completionFixture() AllocationInput {
	input := allocationFixture()
	input.Goals[0].Needed = Strength{Agents: 1}
	input.Goals[1].Needed = Strength{Agents: 1}
	a, b := input.Squads[0].Agents[0], input.Squads[0].Agents[1]
	input.Squads = []AllocationSquad{{ID: "s-a", Agents: []AllocationAgent{a}}, {ID: "s-b", Agents: []AllocationAgent{b}}}
	input.Bids = []AllocationBid{{GoalID: "high", AgentID: "a", Value: 300}, {GoalID: "high", AgentID: "b", Value: 290}, {GoalID: "low", AgentID: "a", Value: 200}, {GoalID: "low", AgentID: "b", Value: 100}}
	return input
}

// Purpose: GOAL_COMPLETE skips only the consecutive current-goal block before
// removal. Removing all of that goal's references must preserve the next other
// goal, even as deleting prefix entries changes numeric cursor indexes.
func TestScheduleCompletionRemovalAndRetention(t *testing.T) {
	for _, remove := range []bool{false, true} {
		t.Run(map[bool]string{false: "retain", true: "remove"}[remove], func(t *testing.T) {
			s, task := nextTask(t, newTestSchedule(t, completionFixture()))
			s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskComplete, RemoveGoal: remove})
			cp := s.Checkpoint()
			wantPlans, wantCursor := 4, 2
			if remove {
				wantPlans, wantCursor = 2, 0
			}
			if len(cp.Allocation.Plans) != wantPlans || cp.Cursor != wantCursor || len(cp.Allocation.Committed) != 0 {
				t.Fatalf("complete transition=%+v", cp)
			}
			if remove && cp.Allocation.HighestUndercommitted != BadUtility {
				t.Fatal("removing complete goal incorrectly recorded unbuilt force demand")
			}
			if !remove && cp.Allocation.HighestUndercommitted != 1000 {
				t.Fatal("retained complete goal did not use source rollback/demand")
			}
			_, task = nextTask(t, s)
			if task == nil || task.GoalID != "low" || task.AgentIDs[0] != "a" {
				t.Fatalf("other goal lost=%+v", task)
			}
		})
	}
}

// Purpose: IN_PROGRESS and ALREADY_MOVED both advance without release. Source
// tests the total committed count at the TOP of the next iteration, never before
// executing the plan that just committed the final army.
func TestScheduleProgressAndAlreadyMovedKeepCommitments(t *testing.T) {
	for _, status := range []TaskStatus{TaskInProgress, TaskAlreadyMoved} {
		s, task := nextTask(t, newTestSchedule(t, allocationFixture()))
		if task == nil {
			t.Fatal("last-army plan was not executed")
		}
		s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: status})
		s, task = nextTask(t, s)
		if task != nil || !s.Checkpoint().Done || len(s.Checkpoint().Allocation.Committed) != 2 {
			t.Fatalf("%s release/extra execution=%+v", status, s.Checkpoint())
		}
	}
}

func transportFixture() AllocationInput {
	input := allocationFixture()
	input.Goals = input.Goals[:1]
	input.Goals[0].Needed = Strength{Agents: 1, Attack: 1}
	a := input.Squads[0].Agents[0]
	a.Strength = Strength{Agents: 1, Attack: 1}
	input.Squads = []AllocationSquad{{ID: "land", Agents: []AllocationAgent{a}}, {ID: "ship-1", Agents: []AllocationAgent{{ID: "ship-1", Class: ClassTransport, Strength: Strength{Agents: 1, Transport: 2}, Executable: true}}}, {ID: "ship-2", Agents: []AllocationAgent{{ID: "ship-2", Class: ClassTransport, Strength: Strength{Agents: 1, Transport: 2}, Executable: true}}}}
	input.Bids = []AllocationBid{{GoalID: "high", AgentID: "a", Value: 100}}
	return input
}

// Purpose: recruit transports even though they do not satisfy the ordinary
// attack-class mask; re-sort only the remaining tail and insert viable new
// matches. A final unsuitable transport must not erase an earlier successful
// recruitment (the source's per-squad match_added reset bug is not retained).
func TestScheduleTransportRecruitmentAccumulatesSuccess(t *testing.T) {
	s, task := nextTask(t, newTestSchedule(t, transportFixture()))
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskNeedsTransport, Needed: &Strength{Agents: 1, Attack: 1, Transport: 2}, TransportBids: []AllocationBid{{GoalID: "high", AgentID: "ship-1", Value: 200}, {GoalID: "high", AgentID: "ship-2", Value: BadUtility}}})
	if len(s.Checkpoint().Allocation.Committed) != 1 || len(s.Checkpoint().Allocation.Plans) != 2 {
		t.Fatalf("recruitment rolled back/lost=%+v", s.Checkpoint())
	}
	s, task = nextTask(t, s)
	if task == nil || task.SquadID != "ship-1" || !task.Satisfied || !reflect.DeepEqual(task.AgentIDs, []string{"a", "ship-1"}) {
		t.Fatalf("transport task=%+v", task)
	}
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskInProgress})
	s, task = nextTask(t, s)
	if task != nil || !s.Checkpoint().Done || len(s.Checkpoint().Allocation.Committed) != 2 {
		t.Fatalf("transport finish=%+v", s.Checkpoint())
	}
}

// Purpose: no usable/existing transport falls through to GOAL_FAILED, records
// post-pathfinding transport deficit and releases every committed army.
// Purpose: Add_Transport_Matches_For_Goal sorts only the unvisited suffix. New
// equal-valued candidates insert BEFORE the equal insertion cursor, unlike the
// stable sort used for existing plans. Preserve that distinct retail tie rule.
func TestScheduleTransportTailOrderingAndEqualInsertion(t *testing.T) {
	input := transportFixture()
	s, task := nextTask(t, newTestSchedule(t, input))
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskNeedsTransport, Needed: &Strength{Agents: 1, Attack: 1, Transport: 2}, TransportBids: []AllocationBid{{GoalID: "high", AgentID: "ship-1", Value: 200}, {GoalID: "high", AgentID: "ship-2", Value: 200}}})
	plans := s.Checkpoint().Allocation.Plans
	if len(plans) != 3 || plans[0].SquadID != "land" || plans[1].SquadID != "ship-2" || plans[2].SquadID != "ship-1" {
		t.Fatalf("source equal insertion order=%+v", plans)
	}
	_, task = nextTask(t, s)
	if task == nil || task.SquadID != "ship-2" {
		t.Fatalf("prefix was re-executed or wrong tie=%+v", task)
	}
	input.Goals[0].RequiredClass = 0
	input.Bids = append(input.Bids, AllocationBid{GoalID: "high", AgentID: "ship-1", Value: 10}, AllocationBid{GoalID: "high", AgentID: "ship-2", Value: 20})
	s, task = nextTask(t, newTestSchedule(t, input))
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskNeedsTransport, Needed: &Strength{Agents: 1, Attack: 1, Transport: 2}, TransportBids: []AllocationBid{{GoalID: "high", AgentID: "ship-1", Value: 200}, {GoalID: "high", AgentID: "ship-2", Value: 150}}})
	plans = s.Checkpoint().Allocation.Plans
	if plans[0].SquadID != "land" || plans[1].SquadID != "ship-1" || plans[2].SquadID != "ship-2" {
		t.Fatalf("existing transport tail sort=%+v", plans)
	}
}

// Purpose: an existing transport reference counts as found even when its new
// bid is BAD. Source advances to it and only frees the undercommit after that
// task; do not rewrite this as immediate failure based on viable new bids only.
// Purpose: the source retains an iterator to the OLD tail head across sorting.
// If an existing transport moves ahead of it, a better NEW transport can be
// inserted too late. The declared safety/correctness mitigation restarts insertion
// at the sorted tail boundary, without revisiting the already executed prefix.
func TestScheduleTransportInsertionStartsAtResortedTail(t *testing.T) {
	input := transportFixture()
	input.Goals[0].RequiredClass = 0
	input.Goals = append(input.Goals, AllocationGoal{ID: "low", TypeID: "attack", Priority: 500, RequiredClass: ClassAttack, Needed: Strength{Agents: 1}})
	input.Bids = append(input.Bids, AllocationBid{GoalID: "low", AgentID: "a", Value: 80}, AllocationBid{GoalID: "high", AgentID: "ship-1", Value: 10})
	s, task := nextTask(t, newTestSchedule(t, input))
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskNeedsTransport, Needed: &Strength{Agents: 1, Attack: 1, Transport: 2}, TransportBids: []AllocationBid{{GoalID: "high", AgentID: "ship-1", Value: 200}, {GoalID: "high", AgentID: "ship-2", Value: 250}}})
	plans := s.Checkpoint().Allocation.Plans
	if len(plans) != 4 || plans[0].SquadID != "land" || plans[1].SquadID != "ship-2" || plans[2].SquadID != "ship-1" || plans[3].GoalID != "low" {
		t.Fatalf("wrong post-sort insertion=%+v", plans)
	}
}

func TestScheduleExistingBadTransportReferenceRetained(t *testing.T) {
	input := transportFixture()
	input.Goals[0].RequiredClass = 0
	input.Bids = append(input.Bids, AllocationBid{GoalID: "high", AgentID: "ship-1", Value: 10})
	s, task := nextTask(t, newTestSchedule(t, input))
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskNeedsTransport, Needed: &Strength{Agents: 1, Attack: 1, Transport: 2}})
	if len(s.Checkpoint().Allocation.Committed) != 1 || s.Checkpoint().Allocation.Plans[1].Utility != BadUtility {
		t.Fatal("existing BAD transport caused premature rollback")
	}
	s, task = nextTask(t, s)
	if task == nil || task.SquadID != "ship-1" || !reflect.DeepEqual(task.AgentIDs, []string{"a"}) {
		t.Fatalf("existing reference task=%+v", task)
	}
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskAlreadyMoved})
	s, task = nextTask(t, s)
	if task != nil || !s.Checkpoint().Done || len(s.Checkpoint().Allocation.Committed) != 0 || s.Checkpoint().Allocation.Needed.Transport != 2 {
		t.Fatalf("pass-end existing BAD release=%+v", s.Checkpoint())
	}
}

func TestScheduleTransportUnavailableFallsThroughFailure(t *testing.T) {
	s, task := nextTask(t, newTestSchedule(t, transportFixture()))
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskNeedsTransport, Needed: &Strength{Agents: 1, Attack: 1, Transport: 2}})
	cp := s.Checkpoint()
	if len(cp.Allocation.Committed) != 0 || cp.Allocation.Needed.Transport != 2 || cp.Allocation.HighestUndercommitted != 1000 {
		t.Fatalf("no transport rollback=%+v", cp)
	}
	s, task = nextTask(t, s)
	if task != nil || !s.Checkpoint().Done {
		t.Fatalf("no transport hung=%+v", s.Checkpoint())
	}
}

// Purpose: CTPGoal executes an understrength nonincremental goal as a no-op
// IN_PROGRESS before the pass-end Free_Undercommitted_Goal. Incremental goals
// keep partial commitments. Do not release earlier than the task boundary.
func TestScheduleUndercommitIsFreedOnlyAfterExecution(t *testing.T) {
	for _, incremental := range []bool{false, true} {
		input := allocationFixture()
		input.Goals[0].Needed.Attack = 20
		input.Goals[0].Incremental = incremental
		s, task := nextTask(t, newTestSchedule(t, input))
		if task == nil || task.Satisfied || task.Incremental != incremental || len(s.Checkpoint().Allocation.Committed) != 2 {
			t.Fatal("premature undercommit release")
		}
		s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskInProgress})
		s, task = nextTask(t, s)
		want := 0
		if incremental {
			want = 2
		}
		if task != nil || !s.Checkpoint().Done || len(s.Checkpoint().Allocation.Committed) != want {
			t.Fatalf("pass-end undercommit=%+v", s.Checkpoint())
		}
	}
}

func TestScheduleReceiptIdempotenceAndInputOwnership(t *testing.T) {
	// Purpose: repeated same receipt is a no-op, conflicting/stale receipt cannot
	// advance twice, and external task/snapshot mutation cannot rewrite decisions.
	input := allocationFixture()
	s := newTestSchedule(t, input)
	input.Squads[0].Agents[0].ID = "foreign"
	s, task := nextTask(t, s)
	id := task.ID
	task.AgentIDs[0] = "foreign"
	again, same := nextTask(t, s)
	if same.ID != id || same.AgentIDs[0] != "a" || !reflect.DeepEqual(s.Checkpoint(), again.Checkpoint()) {
		t.Fatal("pending request not stable/owned")
	}
	out := ExecutionOutcome{TaskID: id, Status: TaskFailed}
	resolved := applyOutcome(t, s, out)
	replayed := applyOutcome(t, resolved, out)
	if !reflect.DeepEqual(resolved.Checkpoint(), replayed.Checkpoint()) {
		t.Fatal("same receipt advanced twice")
	}
	if _, err := resolved.Resolve(context.Background(), ExecutionOutcome{TaskID: id, Status: TaskComplete}); err == nil {
		t.Fatal("conflicting receipt accepted")
	}
	cp := resolved.Checkpoint()
	cp.Allocation.Plans[0].Bids[0].AgentID = "foreign"
	if resolved.Checkpoint().Allocation.Plans[0].Bids[0].AgentID != "a" {
		t.Fatal("checkpoint aliases scheduler")
	}
}

func TestScheduleRejectsInvalidReceiptsAndCancellation(t *testing.T) {
	// Purpose: malformed external observations may not smuggle unknown armies,
	// change another goal's bids, fabricate removal or silently consume a task.
	s, task := nextTask(t, newTestSchedule(t, transportFixture()))
	original := s.Checkpoint()
	for _, out := range []ExecutionOutcome{
		{TaskID: "stale", Status: TaskFailed}, {TaskID: task.ID, Status: TaskStatus("invalid")},
		{TaskID: task.ID, Status: TaskInProgress, RemoveGoal: true},
		{TaskID: task.ID, Status: TaskInProgress, Agents: []AgentExecution{{AgentID: "unknown", Executable: true}}},
		{TaskID: task.ID, Status: TaskInProgress, Agents: []AgentExecution{{AgentID: "a"}, {AgentID: "a"}}},
		{TaskID: task.ID, Status: TaskNeedsTransport, TransportBids: []AllocationBid{{GoalID: "high", AgentID: "a", Value: 100}}},
		{TaskID: task.ID, Status: TaskNeedsTransport, TransportBids: []AllocationBid{{GoalID: "other", AgentID: "ship-1", Value: 100}}},
	} {
		if _, err := s.Resolve(context.Background(), out); err == nil {
			t.Fatalf("malformed receipt accepted=%+v", out)
		}
		if !reflect.DeepEqual(s.Checkpoint(), original) {
			t.Fatal("rejected receipt changed state")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Next cancellation=%v", err)
	}
	if _, err := s.Resolve(ctx, ExecutionOutcome{TaskID: task.ID, Status: TaskFailed}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Resolve cancellation=%v", err)
	}
}

func TestFreshDeferredPlanPreferencePreservesBids(t *testing.T) {
	s := newTestSchedule(t, completionFixture())
	before := s.Checkpoint()
	next, err := s.PreferDeferredGoal("low")
	if err != nil {
		t.Fatal(err)
	}
	p, task := nextTask(t, next)
	if task.GoalID != "low" || !reflect.DeepEqual(next.Checkpoint().Input, before.Input) || !reflect.DeepEqual(s.Checkpoint(), before) {
		t.Fatal("deferred retry rewrote a bid or old pass")
	}
	for _, out := range []ExecutionOutcome{{TaskID: task.ID, Status: TaskDeferred, Needed: &Strength{Transport: 1}}, {TaskID: task.ID, Status: TaskDeferred, Agents: []AgentExecution{{AgentID: "b"}}}, {TaskID: task.ID, Status: TaskDeferred, Agents: []AgentExecution{{AgentID: task.AgentIDs[0], Executable: true}}}} {
		if _, err := p.Resolve(context.Background(), out); err == nil {
			t.Fatal("child deferral changed force demand or unrelated execution")
		}
	}
	if _, err := p.PreferDeferredGoal("high"); err == nil {
		t.Fatal("pending task was reprioritized")
	}
}
