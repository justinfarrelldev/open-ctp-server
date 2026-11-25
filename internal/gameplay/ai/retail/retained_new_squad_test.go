package retail

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestRetainedNewSquadPreservesPruningAndAppointments(t *testing.T) {
	ctx := context.Background()
	goalType := "GOAL_SETTLE_LAND"
	identity := scheduleIdentity()
	identity.Pass = 20
	goal := func(id string, sequence uint64, priority Utility) AllocationGoal {
		return AllocationGoal{ID: id, TypeID: goalType, Sequence: sequence, Priority: priority, RequiredClass: ClassSpecial, Needed: Strength{Agents: 1}}
	}
	input := AllocationInput{Budgets: []rules.OriginalAIGoalElement{{GoalID: goalType, MaxEval: 2}}, Goals: []AllocationGoal{goal("first", 1, 100), goal("second", 2, 80), goal("pruned", 3, 60)},
		Squads: []AllocationSquad{{ID: "mover", Agents: []AllocationAgent{{ID: "mover", Class: ClassSpecial, Executable: true, Strength: Strength{Agents: 1}}}}}, Bids: []AllocationBid{{GoalID: "first", AgentID: "mover", Value: 100}}}
	prior, err := NewSchedule(ctx, identity, input)
	if err != nil {
		t.Fatal(err)
	}
	beforeMove, first, err := prior.Next(ctx)
	if err != nil || first == nil || first.GoalID != "first" {
		t.Fatalf("first task: %+v %v", first, err)
	}
	resolved, err := beforeMove.Resolve(ctx, ExecutionOutcome{TaskID: first.ID, Status: TaskInProgress, Agents: []AgentExecution{{AgentID: "mover", Executable: false}}})
	if err != nil {
		t.Fatal(err)
	}
	prior, _, err = resolved.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before := prior.Checkpoint()
	identity.Pass++
	newSquad := AllocationSquad{ID: "nomads", Agents: []AllocationAgent{{ID: "nomads", Class: ClassSpecial, Executable: true, NeedsOrders: true}}}
	bids := []AllocationBid{{GoalID: "first", AgentID: "nomads", Value: 120}, {GoalID: "second", AgentID: "nomads", Value: 80}}
	fresh := AllocationStrength{AgentID: "nomads", Strength: Strength{Agents: 1}}
	next, err := ResumeRetainedCycleWithNewSquad(ctx, prior, identity, newSquad, bids, fresh)
	if err != nil {
		t.Fatal(err)
	}
	cp := next.Checkpoint()
	if !reflect.DeepEqual(before, prior.Checkpoint()) || !reflect.DeepEqual(cp.Input.Squads[:1], before.Input.Squads) || !reflect.DeepEqual(cp.Allocation.Committed, before.Allocation.Committed) || !reflect.DeepEqual(cp.Allocation.PrunedGoalIDs, before.Allocation.PrunedGoalIDs) || !reflect.DeepEqual(cp.Allocation.Plans[:len(before.Allocation.Plans)], before.Allocation.Plans) || len(cp.Allocation.Plans) != len(before.Allocation.Plans)+2 {
		t.Fatalf("retained input or precedence changed: %+v", cp)
	}
	_, err = ResumeRetainedCycleWithNewSquad(ctx, prior, identity, newSquad, append(bids, AllocationBid{GoalID: "pruned", AgentID: "nomads", Value: 900}), fresh)
	if err == nil {
		t.Fatal("fresh squad received a bid outside the retained pruned list")
	}
	for {
		var task *ExecutionTask
		next, task, err = next.Next(ctx)
		if err != nil || task == nil {
			t.Fatalf("next real task unavailable: %+v %v", task, err)
		}
		if task.CanExecute {
			if task.GoalID != "second" || !task.Satisfied || !reflect.DeepEqual(task.AgentIDs, []string{"nomads"}) {
				t.Fatalf("unexpected executable task: %+v", task)
			}
			break
		}
		next, err = next.Resolve(ctx, ExecutionOutcome{TaskID: task.ID, Status: TaskAlreadyMoved})
		if err != nil {
			t.Fatal(err)
		}
	}
}
