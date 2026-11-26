package engine

import (
	"slices"
	"testing"
)

func TestCapturedSquadChangeGoalReads(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	slot := s.NativeSourceTurn.Scheduler.Slots[1]
	var sample NativeSourceGoal
	for _, g := range slot.Goals {
		if g.Evaluation != nil && g.Evaluation.Explore != nil {
			sample = g
			break
		}
	}
	if sample.Evaluation == nil {
		t.Fatal("no captured Explore")
	}
	actor := sample.Evaluation.Callback.Actor
	goals := make([]NativeSourceGoal, 24)
	for i := range goals {
		goals[i] = sample
	}
	single := testing.AllocsPerRun(3, func() {
		if err := validateSquadChangeGoals(s, actor, r, goals[:1], slot.Work); err != nil {
			t.Fatal(err)
		}
	})
	multiple := testing.AllocsPerRun(3, func() {
		if err := validateSquadChangeGoals(s, actor, r, goals, slot.Work); err != nil {
			t.Fatal(err)
		}
	})
	if multiple >= 8*single {
		t.Fatalf("per-row preparations: 1 row %.0f allocations, %d rows %.0f", single, len(goals), multiple)
	}
	corrupt := slices.Clone(goals)
	e := *sample.Evaluation
	e.Callback.FrameGeneration++
	e.Callback.NativeIdentityHash = "different"
	corrupt[len(corrupt)-1].Evaluation = &e
	want := validateNativeSourceExploreDecision(s, actor, corrupt[len(corrupt)-1], r)
	if got := validateSquadChangeGoals(s, actor, r, corrupt, slot.Work); got == nil || want == nil || got.Error() != want.Error() {
		t.Fatalf("late corrupt row got %v want %v", got, want)
	}
	t.Logf("1/24 rows: %.0f/%.0f allocations", single, multiple)
}
