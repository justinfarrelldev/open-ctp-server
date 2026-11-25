package engine

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Scheduler::Match_Resources revisits retained plans when committed < total;
// Process_Squad_Changes does not erase them or reset either live agent.
func TestNativeSourceMatchedMoveReachesLaterSquadAndMatchCallbacks(t *testing.T) {
	matched := NativeSourceCallbackReference{
		Actor: "ai", EventActor: "ai", EventKind: NativeSourceEventProcessMatches,
		Callback: NativeSourceCallbackMatchResources, CallbackOrdinal: 1,
		FrameTurn: 7, PlayerRound: 3, ParticipantInvocation: 5, EventSerial: 10, FrameGeneration: 20,
	}
	work := &NativeSourceSchedulerWork{TotalAgents: 2, CommittedAgents: 1, Matching: &NativeSourceMatchingPass{
		Callback: matched, Move: &NativeSourceMatchedMove{Complete: true, Steps: []NativeSourceCallbackReference{{FrameGeneration: 21}, {FrameGeneration: 22}, {FrameGeneration: 23}, {FrameGeneration: 24}}},
	}}
	later := matched
	later.EventSerial, later.MatchCycle, later.FrameGeneration = 12, 1, 25
	later.Callback, later.CallbackOrdinal = NativeSourceCallbackProcessSquadChanges, 0
	if !nativeSourceMovedCycles("ai", work, later) {
		t.Fatal("later Process_Squad_Changes sent a real move with two retained squads to the BeginScheduler-only path")
	}
	later.Callback, later.CallbackOrdinal, later.FrameGeneration = NativeSourceCallbackMatchResources, 1, 26
	if !nativeSourceMovedCycles("ai", work, later) {
		t.Fatal("later Match_Resources did not consider the retained matching traversal")
	}
	later.ParticipantInvocation++
	if nativeSourceMovedCycles("ai", work, later) {
		t.Fatal("a new invocation reused the moved traversal")
	}
}

// CTPAgent::Follow_Path marks just the moving agent non-executable. When a
// later plan names the already satisfied goal, CTPGoal::Execute_Task returns
// ALREADY_MOVED; an independent goal can still execute with the other agent.
func TestNativeSourceMatchedMoveTail(t *testing.T) {
	ctx := context.Background()
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "ai", Turn: 7, RulesVersion: "test", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 10}
	ref := NativeSourceCallbackReference{Actor: id.PlayerID, EventActor: id.PlayerID, FrameTurn: int(id.Turn), RulesHash: id.RulesHash, ProgramHash: id.AIHash, EventSerial: id.Pass}
	for _, tc := range []struct {
		name                  string
		anotherGoal, unranked bool
	}{
		{name: "same goal already moved"},
		{name: "another executable match", anotherGoal: true},
		{name: "unknown lower-ranked match with a free agent", unranked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const goalType = "GOAL_SETTLE_LAND"
			goal := NativeSourceGoal{Sequence: 1, TypeID: goalType, Evaluation: &NativeSourceGoalEvaluation{Settlement: &NativeSourceSettlementEvaluation{}}}
			goals := []NativeSourceGoal{goal}
			first := nativeSourceGoalAllocationID(goal)
			input := retail.AllocationInput{
				Budgets: []rules.OriginalAIGoalElement{{GoalID: goalType, MaxEval: 2}},
				Goals:   []retail.AllocationGoal{{ID: first, TypeID: goalType, Sequence: 1, Priority: 100, RequiredClass: retail.ClassSpecial, Needed: retail.Strength{Agents: 1}}},
				Squads: []retail.AllocationSquad{
					{ID: "mover", Agents: []retail.AllocationAgent{{ID: "mover", Class: retail.ClassSpecial, Executable: true}}},
					{ID: "other", Agents: []retail.AllocationAgent{{ID: "other", Class: retail.ClassSpecial, Executable: true}}},
				},
				FreshStrengths: []retail.AllocationStrength{{AgentID: "mover", Strength: retail.Strength{Agents: 1}}, {AgentID: "other", Strength: retail.Strength{Agents: 1}}},
				Bids:           []retail.AllocationBid{{GoalID: first, AgentID: "mover", Value: 100}, {GoalID: first, AgentID: "other", Value: 80}},
			}
			if tc.anotherGoal {
				input.Squads = append(input.Squads, retail.AllocationSquad{ID: "idle", Agents: []retail.AllocationAgent{{ID: "idle", Executable: true}}})
				goal.Sequence++
				second := nativeSourceGoalAllocationID(goal)
				goals = append(goals, goal)
				input.Goals = append(input.Goals, retail.AllocationGoal{ID: second, TypeID: goalType, Sequence: 2, Priority: 50, RequiredClass: retail.ClassSpecial, Needed: retail.Strength{Agents: 1}})
				input.Bids = append(input.Bids, retail.AllocationBid{GoalID: second, AgentID: "other", Value: 60})
			}
			if tc.unranked {
				goals = append(goals, NativeSourceGoal{Sequence: 2, TypeID: "GOAL_EXPLORE", Evaluation: &NativeSourceGoalEvaluation{Unavailable: "unobserved-target"}})
			}
			schedule, err := retail.NewSchedule(ctx, id, input)
			if err != nil {
				t.Fatal(err)
			}
			pending, task, err := schedule.Next(ctx)
			if err != nil || task == nil || !task.CanExecute || !task.Satisfied || !reflect.DeepEqual(task.AgentIDs, []string{"mover"}) {
				t.Fatalf("first task = %+v, %v", task, err)
			}
			before := pending.Checkpoint()
			terminal, tail, err := resolveNativeSourceMatchedMoveTail(ctx, pending, ref, goals, 12)
			if !reflect.DeepEqual(pending.Checkpoint(), before) {
				t.Fatal("checking the move tail consumed the pending task or changed a retained agent")
			}
			if tc.anotherGoal || tc.unranked {
				if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || terminal != nil || tail != nil {
					t.Fatalf("unsupported follow-on was not denied: %v", err)
				}
				if tc.anotherGoal {
					checkNativeMovedCycleWithExecutableCommitment(t, pending, task, goals)
				}
				return
			}
			if err != nil || tail == nil || len(tail.TaskIDs) != 1 {
				t.Fatalf("same-pass AlreadyMoved tail = %+v, %v", tail, err)
			}
			cp := terminal.Checkpoint()
			if !cp.Done || len(cp.Allocation.Plans) != 2 || len(cp.Allocation.Committed) != 1 || cp.Input.Squads[0].Agents[0].Executable || !cp.Input.Squads[1].Agents[0].Executable {
				t.Fatalf("retained allocation or agent flags lost: %+v", cp)
			}
			if err := replayNativeSourceMatchingNoActionTail(ctx, tail, ref, cp, task.ID, "mover"); err != nil {
				t.Fatal(err)
			}
			if err := proveNativeSourceMovedCycleExhaustion(ctx, terminal, goals, 15); err != nil {
				t.Fatalf("later matching cycle: %v", err)
			}
		})
	}
}

func checkNativeMovedCycleWithExecutableCommitment(t *testing.T, pending *retail.Schedule, task *retail.ExecutionTask, goals []NativeSourceGoal) {
	t.Helper()
	ctx := context.Background()
	moved, err := pending.Resolve(ctx, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: "mover", Executable: false}}})
	if err != nil {
		t.Fatal(err)
	}
	for {
		var next *retail.ExecutionTask
		moved, next, err = moved.Next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if next == nil {
			break
		}
		// Build a terminal component fixture whose second commitment did not
		// spend its agent's execution. A Done cursor alone is not evidence.
		status := retail.TaskAlreadyMoved
		if next.CanExecute {
			status = retail.TaskInProgress
		}
		moved, err = moved.Resolve(ctx, retail.ExecutionOutcome{TaskID: next.ID, Status: status})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := proveNativeSourceMovedCycleExhaustion(ctx, moved, goals, 15); !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
		t.Fatalf("terminal checkpoint hid a later executable commitment: %v", err)
	}
}

func TestNativeIncrementalTaskMayMoveBeforeFullySatisfied(t *testing.T) {
	task := retail.ExecutionTask{Incremental: true, CanExecute: true, AgentIDs: []string{"defender"}}
	if !nativeSourceTaskCanAct(&task) {
		t.Fatal("incremental defender denied")
	}
	task.Incremental = false
	if nativeSourceTaskCanAct(&task) {
		t.Fatal("unsatisfied nonincremental goal moved")
	}
	task.Satisfied = true
	task.Complete = true
	if nativeSourceTaskCanAct(&task) {
		t.Fatal("completed goal moved")
	}
}
