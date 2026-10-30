package ai

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestSchedulerOwnCityAndAbsentSettlerDoNotCertifyUnprovedFoundingBody(t *testing.T) {
	ctx := context.Background()
	state, policy := schedulerRuntimeFixture(t)
	state.Units[0].TileID = "t2-2"
	in := ownedRallyPassInput(t, state)
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeSettlementRuntimeHistory(ctx, batch); err != nil {
		t.Fatal(err)
	}
	step, err := StepSettlementScheduler(ctx, batch.Input(), policy)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandFoundCity {
		t.Fatal(step, err)
	}
	transition, err := PrepareSettlementSchedulerCheckpoint(ctx, batch.Input(), policy, step.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, transition); err != nil {
		t.Fatal(err)
	}
	work, err := batch.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("unproved-founding"), RNG: noSettlementCheckpointRNG{}}
	history := &schedulerActualHistory{}
	commandID := "source-found-" + strings.TrimPrefix(step.Runtime.Body.TaskID, "retail-task-")
	applySchedulerActual(t, &state, step.Command, work, sources, history, commandID)
	// Remove ONLY optional post-body metadata from the reader. The real ordinary
	// founded city and actual consumed settler still exist in the snapshot. A
	// legacy/missing record cannot be upgraded into a proved command result.
	for i := range history.entries {
		history.entries[i].Observation.Founding = nil
	}
	current := ownedRallyPassInput(t, state)
	result, err := PlanSettlementSchedulerCommand(ctx, current, policy, schedulerHistoryReader{history: history, input: current})
	if err != nil || result.Known || result.Finished || result.Command != nil || result.Runtime == nil || result.Runtime.Body == nil || len(result.Runtime.Schedule.Allocation.Committed) == 0 {
		t.Fatalf("absence became fake actual consumed-body proof: %+v/%v", result, err)
	}
}
