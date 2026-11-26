package engine

import (
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeCompletionHistoryCapture(tb testing.TB) (State, string, *NativeSourceSchedulerWork, *rules.RuntimeRules) {
	tb.Helper()
	state, r := nativeSchedulerWorkCapture(tb)
	for _, slot := range state.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil {
			continue
		}
		n := 0
		for _, p := range w.MatchingHistory {
			if p.Completion != nil {
				n++
			}
		}
		if n >= 3 {
			return state, w.MatchingHistory[0].Callback.Actor, w, r
		}
	}
	tb.Fatal("capture lacks repeated retained-cycle completions")
	return State{}, "", nil, nil
}

func TestNativeMatchingCompletionHistoryWorkBudget(t *testing.T) {
	s, a, w, r := nativeCompletionHistoryCapture(t)
	start := time.Now()
	alloc := testing.AllocsPerRun(5, func() {
		if err := validateNativeSourceMatchingWork(s, a, w, r); err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("%.0f allocs, warmup + five validations %v", alloc, time.Since(start))
	// Base f2cad04d needs over 6000 allocations for the same captured work.
	if alloc > 4200 {
		t.Fatalf("repeated completion validation: %.0f allocations", alloc)
	}
}

func TestNativeMatchingCompletionHistoryRejectsMutableInputs(t *testing.T) {
	state, actor, work, r := nativeCompletionHistoryCapture(t)
	validate := func() error { return validateNativeSourceMatchingWork(state, actor, work, r) }
	var completions []*NativeSourceMatchingPass
	for _, p := range work.MatchingHistory {
		if p.Completion != nil {
			completions = append(completions, p)
		}
	}
	last := completions[len(completions)-1]
	founding := historicalFoundingPass(work, last.Callback, last.Completion.FoundingDigest)
	if founding == nil || len(work.AgentDeaths) == 0 {
		t.Fatal("expected physical founding and death")
	}
	for _, tc := range []struct {
		name   string
		mutate func() func()
	}{
		{"founding checkpoint", func() func() { founding.Checkpoint[0] ^= 1; return func() { founding.Checkpoint[0] ^= 1 } }},
		{"physical death", func() func() {
			death := &work.AgentDeaths[0]
			old := death.UnitID
			death.UnitID += "changed"
			return func() { death.UnitID = old }
		}},
		{"later goal link", func() func() {
			proof := last.Completion
			old := proof.GoalID
			proof.GoalID += "changed"
			return func() { proof.GoalID = old }
		}},
		{"later policy link", func() func() {
			proof := last.Completion
			proof.RemoveWhenComplete = !proof.RemoveWhenComplete
			return func() { proof.RemoveWhenComplete = !proof.RemoveWhenComplete }
		}},
		{"later predecessor", func() func() {
			proof := last.Completion
			old := proof.PreviousDigest
			proof.PreviousDigest = last.Digest
			return func() { proof.PreviousDigest = old }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validate(); err != nil {
				t.Fatal(err)
			}
			undo := tc.mutate()
			defer undo()
			if err := validate(); err == nil {
				t.Fatal("accepted mutated work at identical revision")
			}
		})
	}
}
