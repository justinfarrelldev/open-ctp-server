package retail

import (
	"context"
	"testing"
)

// AI-046: only the reverse prefix which fits is transferred; capacity overflow
// never detaches the remainder or fabricates its death. Full targets move none.
func TestRallyPassCapacityBoundGroupKeepsLiveSourceRemainder(t *testing.T) {
	for _, targetUnits := range []int64{11, 12} {
		f := rallyPassFrame()
		f.Agents = f.Agents[:2]
		for i := range f.Agents {
			f.Agents[i].Position.X = 0
			f.Agents[i].PositionFilled = RallyDecision{Value: true, Known: true}
		}
		f.Agents[0].Units = targetUnits
		f.Agents[1].Units = 3
		pass, step, err := newTestRallyPass(t, f).Next(context.Background(), f)
		if err != nil || step.Action == nil || step.Action.Kind != RallyGroup {
			t.Fatal("capacity source group did not start", err)
		}
		f.Revision++
		f.Agents[0].Units = 12
		f.Agents[1].Units = 3 - (12 - targetUnits)
		pass, err = pass.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: true})
		if err != nil {
			t.Fatalf("capacity-qualified grouping incorrectly required source death target=%d err=%v", targetUnits, err)
		}
		if pass.Checkpoint().Cursor != 1 {
			t.Fatal("partial body did not advance original iterator")
		}
		_, next, err := pass.Next(context.Background(), f)
		if err != nil || next.Action == nil || next.Action.ActorID != "B" || next.Action.OtherID != "A" || next.ReadyForGoal {
			t.Fatal("live remainder was skipped or falsely completed", err)
		}
	}
}
