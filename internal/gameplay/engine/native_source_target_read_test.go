package engine

import "testing"

func TestTargetReadRechecksBorrowedGoalCount(t *testing.T) {
	s := unrankedMatchingFixture(t)
	measure := func(uninterrupted bool) float64 {
		read := targetCallbackRead{uninterrupted: uninterrupted}
		return testing.AllocsPerRun(4, func() {
			n, err := read.activeGoalCount(s, "GOAL_EXPLORE")
			if err != nil || n != 0 {
				t.Fatal(n, err)
			}
		})
	}
	if measure(true) >= measure(false) {
		t.Fatal("repeated synchronous scheduler scan")
	}
	s.state.NativeSourceTurn.Scheduler.Slots[31].NewGoals = []NativeSourceGoal{{}}
	if _, err := (targetCallbackRead{}).activeGoalCount(s, "GOAL_EXPLORE"); err == nil {
		t.Fatal("borrowed goal count ignored corrupt history")
	}
}
