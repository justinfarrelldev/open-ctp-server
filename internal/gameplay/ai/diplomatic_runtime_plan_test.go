package ai

import (
	"context"
	"testing"
)

func TestDiplomaticRuntimePlanRequiresActualSourceAndNeverInventsBookkeepingCommand(t *testing.T) {
	ctx := context.Background()
	p := diplomaticRuntimeProgram(t)
	input := diplomaticRuntimeInput(p)
	m, err := NewDiplomaticRuntime(ctx, input, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanDiplomaticRuntime(ctx, input, p, m, nil)
	if err != nil || plan.Command != nil || plan.Checkpoint == nil || plan.HistoryPending {
		t.Fatal("constructor must compose with caller's ordinary command", err)
	}
	input.EventSequence = 1
	input.Projection.Revision = 1
	if _, err := PlanDiplomaticRuntime(ctx, input, p, m, nil); err == nil {
		t.Fatal("missing owner history reconstructed")
	}
}
