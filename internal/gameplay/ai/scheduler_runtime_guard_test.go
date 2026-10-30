package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func schedulerRuntimeBirth(t *testing.T) (ControllerInput, *SettlementRuntimePolicy, *SchedulerRuntime) {
	t.Helper()
	ctx := context.Background()
	state, p := schedulerRuntimeFixture(t)
	in := ownedRallyPassInput(t, state)
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeSettlementRuntimeHistory(ctx, batch); err != nil {
		t.Fatal(err)
	}
	step, err := StepSettlementScheduler(ctx, batch.Input(), p)
	if err != nil || !step.Known {
		t.Fatal(err)
	}
	return batch.Input(), p, step.Runtime
}
func TestSchedulerRuntimeRejectsForgedSourceBirthCohortAndCompletion(t *testing.T) {
	in, p, birth := schedulerRuntimeBirth(t)
	ctx := context.Background()
	for _, kind := range []string{"generation", "target", "cohort", "complete"} {
		t.Run(kind, func(t *testing.T) {
			next, err := cloneSchedulerRuntime(*birth)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "generation":
				next.Generation++
				next.Schedule.Identity.Pass++
			case "target":
				next.Targets[0].TileID = "t4-2"
				next.Body.TargetTileID = "t4-2"
			case "cohort":
				next.Cohorts[0].UnitIDs = []string{"substituted"}
				next.Body.Move.UnitIDs = []string{"substituted"}
			case "complete":
				schedule, err := schedulerRuntimeSchedule(ctx, next)
				if err != nil {
					t.Fatal(err)
				}
				schedule, err = schedule.Resolve(ctx, retail.ExecutionOutcome{TaskID: next.Schedule.Pending.ID, Status: retail.TaskComplete})
				if err != nil {
					t.Fatal(err)
				}
				next.Schedule = schedule.Checkpoint()
				next.Body = nil
			}
			if _, err := PrepareSettlementSchedulerCheckpoint(ctx, in, p, &next); err == nil {
				t.Fatal("raw source draft bypassed actual task birth/body proof", kind)
			}
		})
	}
}

// Native FAILED before any PerformOrderHere must release commitments without
// fabricating a prior execution attempt. An independently observed new city at
// the path target invalidates this body while the actor remains available.
func TestSchedulerFailedUnissuedBodyPreservesActualExecutionAvailability(t *testing.T) {
	in, p, issued := schedulerRuntimeBirth(t)
	ctx := context.Background()
	r, err := cloneSchedulerRuntime(*issued)
	if err != nil {
		t.Fatal(err)
	}
	// Native Next has requested this task, but no ordinary body has been issued.
	body, err := beginSchedulerTask(ctx, in, p, r, *r.Schedule.Pending)
	if err != nil {
		t.Fatal(err)
	}
	r.Body = &body
	in.Projection.Revision++
	in.Projection.Cities = append(in.Projection.Cities, visibility.CityProjection{ID: "new-observed-obstacle", OwnerID: "enemy", TileID: body.TargetTileID, Population: 1, Observed: in.Projection.Turn})
	for i := range in.Projection.Tiles {
		if in.Projection.Tiles[i].ID == body.TargetTileID {
			in.Projection.Tiles[i].Planning.Accessible = false
			in.Projection.Tiles[i].Planning.Domains = nil
		}
	}
	frame, err := prepareSchedulerTaskFrame(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	command, outcome, known, err := advanceSchedulerTask(ctx, in, p, &r, frame)
	if err != nil || !known || command != nil || outcome == nil || outcome.Status != retail.TaskFailed {
		t.Fatalf("actual unissued failed body %+v/%+v/%v", command, outcome, err)
	}
	if len(outcome.Agents) != 1 || !outcome.Agents[0].Executable {
		t.Fatal("failed task disabled an army without actual source order attempt", outcome)
	}
}
