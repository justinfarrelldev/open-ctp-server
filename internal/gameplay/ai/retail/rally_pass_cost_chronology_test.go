package retail

import (
	"context"
	"testing"
)

// CTPGoal::Execute_Task checks Goal_Too_Expensive BEFORE Ok_To_Rally and
// regardless of RallyComplete. Cost failure is not permission to pursue goal.
func TestRallyPassNativeExpenseFailsBeforePermissionOrCompleteSkip(t *testing.T) {
	for _, complete := range []bool{false, true} {
		f := rallyPassFrame()
		f.TooExpensive = RallyDecision{Value: true, Known: true}
		f.Permission = RallyDecision{Known: true}
		if complete {
			f.Agents = f.Agents[:1]
		}
		_, step, err := newTestRallyPass(t, f).Next(context.Background(), f)
		if err != nil || !step.Done || step.ReadyForGoal || step.Status != TaskFailed || step.Action != nil {
			t.Fatalf("native expense became successful skip complete=%t step=%+v err=%v", complete, step, err)
		}
	}
	f := rallyPassFrame()
	f.TooExpensive = RallyDecision{}
	f.Permission = RallyDecision{Known: true}
	f.Agents = f.Agents[:1]
	_, step, err := newTestRallyPass(t, f).Next(context.Background(), f)
	if err != nil || step.Known || step.ReadyForGoal || step.Action != nil {
		t.Fatal("unknown earlier native expense erased by later complete/permission skip")
	}
}
