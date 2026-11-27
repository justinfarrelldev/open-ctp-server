package engine

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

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

func TestPositionGoalWriterMarksSelectedAndNormalizedSlots(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	prior := s.state.NativeSourceTurn.Scheduler
	prior.Slots[5].Work.Matching = &NativeSourceMatchingPass{Move: &NativeSourceMatchedMove{}}
	writer, slots := clonePositionGoalScheduler(prior, 9)
	if slots != 1<<5|1<<9 || !reflect.DeepEqual(writer, cloneNativeSourceScheduler(prior)) {
		t.Fatalf("writer slots %032b", slots)
	}
}
