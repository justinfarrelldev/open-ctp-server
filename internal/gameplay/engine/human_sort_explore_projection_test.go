package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestProjectedExploreRunSkipsNoInterveningGoal(t *testing.T) {
	e := &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{}}
	rows := []NativeSourceGoal{{Sequence: 1, Evaluation: e}, {Sequence: 2}, {Sequence: 3, Evaluation: e}, {Sequence: 4, Evaluation: e}, {Sequence: 5, Evaluation: e}, {Sequence: 6}}
	projected := []retail.AllocationGoal{{Sequence: 1}, {Sequence: 3}, {Sequence: 4}, {Sequence: 5}, {Sequence: 6}}
	run := projectedExploreRun(rows, projected)
	if run.start != 2 || len(run.goals) != 3 {
		t.Fatalf("wrong retained run: %+v", run)
	}
	projected[2].Sequence = 77
	if run.goals[1].Sequence != 4 {
		t.Fatal("shared projected checkpoint")
	}
	if len(projectedExploreRun(rows, projected).goals) != 0 {
		t.Fatal("misaligned projected goals admitted")
	}
}
