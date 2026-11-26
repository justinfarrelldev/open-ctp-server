package engine

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceMatchResourcesStagesExactSecondTask(t *testing.T) {
	ctx := context.Background()
	for _, follow := range []string{"GOAL_GOODY_HUT", "GOAL_EXPLORE"} {
		t.Run(follow, func(t *testing.T) { checkIndependentMoveTask(t, ctx, follow) })
	}
}

func checkIndependentMoveTask(t *testing.T, ctx context.Context, hut string) {
	t.Helper()
	const settle = "GOAL_SETTLE_LAND"
	identity := retail.ScheduleIdentity{GameID: 1, PlayerID: "ai", Turn: 1, RulesVersion: "test", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 68}
	input := retail.AllocationInput{
		Budgets: []rules.OriginalAIGoalElement{{GoalID: settle, MaxEval: 1}, {GoalID: hut, MaxEval: 1}},
		Goals: []retail.AllocationGoal{
			{ID: "settle", TypeID: settle, Sequence: 1, Needed: retail.Strength{Agents: 1}, RequiredClass: retail.ClassExplore, Priority: 900000},
			{ID: "hut", TypeID: hut, Sequence: 2, TypeOrder: 1, Needed: retail.Strength{Agents: 1}, RequiredClass: retail.ClassExplore, Priority: 85000},
		},
		Squads: []retail.AllocationSquad{
			{ID: "first", Agents: []retail.AllocationAgent{{ID: "first", Executable: true, Class: retail.ClassExplore}}},
			{ID: "second", Agents: []retail.AllocationAgent{{ID: "second", Executable: true, Class: retail.ClassExplore}}},
		},
		FreshStrengths: []retail.AllocationStrength{{AgentID: "first", Strength: retail.Strength{Agents: 1}}, {AgentID: "second", Strength: retail.Strength{Agents: 1}}},
		Bids:           []retail.AllocationBid{{GoalID: "settle", AgentID: "first", Value: 900000}, {GoalID: "settle", AgentID: "second", Value: 899999}, {GoalID: "hut", AgentID: "second", Value: 85000}},
	}
	first, err := retail.NewSchedule(ctx, identity, input)
	if err != nil {
		t.Fatal(err)
	}
	first, task, err := first.Next(ctx)
	if err != nil || task == nil || task.AgentIDs[0] != "first" {
		t.Fatalf("first task: %#v %v", task, err)
	}
	if _, _, err := drainNativeSourceMatchingNoActionTail(ctx, mustResolvePairedTest(t, first, task)); err == nil {
		t.Fatal("one-body tail silently consumed an independent executable task")
	}
	pending, err := nativeSourcePairedPending(ctx, first, task.ID, "first")
	if err != nil {
		t.Fatal(err)
	}
	firstRaw, firstHash, err := retail.EncodeSchedule(first)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, secondHash, err := retail.EncodeSchedule(pending)
	if err != nil {
		t.Fatal(err)
	}
	bind := pairedReplayBinding{identity, task.ID, "first"}
	validate := func(b pairedReplayBinding) error { return b.check(firstRaw, firstHash, secondRaw, secondHash) }
	if n := testing.AllocsPerRun(3, func() {
		if err := validate(bind); err != nil {
			t.Fatal(err)
		}
	}); n > 1 {
		t.Fatalf("exact second-task check allocated %.0f", n)
	}
	for _, edit := range []func(*pairedReplayBinding){func(b *pairedReplayBinding) { b.identity.Pass++ }, func(b *pairedReplayBinding) { b.taskID = "stale" }, func(b *pairedReplayBinding) { b.armyID = "second" }} {
		wrong := bind
		edit(&wrong)
		if validate(wrong) == nil {
			t.Fatal("rebound replay")
		}
	}
	for _, raw := range [][]byte{firstRaw, secondRaw} {
		raw[0] ^= 1
		if validate(bind) == nil {
			t.Fatal("corrupt bytes with retained digest")
		}
		raw[0] ^= 1
	}
	if err := bind.check(firstRaw, firstHash, secondRaw, firstHash); err == nil {
		t.Fatal("wrong second digest")
	}
	cp := pending.Checkpoint()
	if cp.Pending.GoalID != "hut" || cp.Pending.AgentIDs[0] != "second" || cp.Serial != 3 || cp.Input.Squads[0].Agents[0].Executable || !cp.Input.Squads[1].Agents[0].Executable || first.Checkpoint().Serial != 1 {
		t.Fatalf("second work has wrong ordering or mutated the first: %+v", cp)
	}
	if _, err := nativeSourcePairedPending(ctx, first, task.ID, "second"); err == nil {
		t.Fatal("different founder admitted")
	}
}

func mustResolvePairedTest(t *testing.T, s *retail.Schedule, task *retail.ExecutionTask) *retail.Schedule {
	t.Helper()
	next, err := s.Resolve(context.Background(), retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: task.AgentIDs[0], Executable: false}}})
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func TestNativeSourceQueuedFoundingLoadsOnlyAtItsExactWorkAndQueue(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_PAIRED_MATCH_STATE")
	if path == "" {
		t.Skip("requires the generated staged three-country checkpoint")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if state.Revision != 7 || len(state.Cities) != 0 || len(state.Units) != 6 {
		t.Fatal("the first receipt is not queued-only")
	}
	const actor = "account-8"
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	pass, work := nativeSourceCurrentPairedMatch(state, actor)
	if pass == nil || pass.Move != nil || pass.Founding.ClearConsumed || pass.Founding.OrderConsumed {
		t.Fatal("the first receipt claimed a physical child")
	}
	task, err := OwnNativeSourceMatchingTask(state, actor)
	if err != nil || task == nil || task.UnitID != "settler-8-2" || task.NextTileID != "tile-12-22" || task.GoalTypeID != "GOAL_GOODY_HUT" {
		t.Fatalf("second task: %+v, %v", task, err)
	}
	before := pass.Paired.WorkHash
	pass.Paired.WorkHash = strings.Repeat("0", 64)
	if err := validateNativeSourceMatchingWork(state, actor, work, r); err == nil {
		t.Fatal("unrelated work admitted")
	}
	pass.Paired.WorkHash = before
	q := state.NativeSourceTurn.Events.Queue
	q[0], q[1] = q[1], q[0]
	if err := validateNativeSourceMatchingWork(state, actor, work, r); err == nil {
		t.Fatal("out-of-order physical children admitted")
	}
}
