package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestSchedulerBatchRejectsMalformedOriginalComponent(t *testing.T) {
	in, _, _ := schedulerRuntimeBirth(t)
	root, err := controllerWorkRoot(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	root[schedulerRuntimeWorkKey] = json.RawMessage(`{"data":"","sha256":"invalid"}`)
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	work, err := engine.NewAIPlayerWork(in.Projection.ViewerPlayerID, in.Projection.Turn, in.Work.Sequence, raw)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work
	if _, err := NewControllerWorkBatch(context.Background(), in); err == nil {
		t.Fatal("original malformed scheduler component bypassed batch root gate")
	}
}

func TestSchedulerBatchRejectsRawGenerationLaundering(t *testing.T) {
	ctx := context.Background()
	in, _, runtime := schedulerRuntimeBirth(t)
	before := schedulerRawDraft(t, in, runtime)
	batch, err := NewControllerWorkBatch(ctx, before)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := cloneSchedulerRuntime(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	changed.Generation++
	changed.Schedule.Identity.Pass++
	after := schedulerRawDraft(t, before, &changed)
	transition := &engine.AIWorkTransition{ExpectedSequence: before.Work.Sequence, ExpectedHash: before.Work.ContentHash, Next: *after.Work}
	if err := batch.Append(ctx, transition); err == nil {
		t.Fatal("raw scheduler generation advanced before actual pass completed")
	}
}

func TestSchedulerBatchUsesSharedRallyReservationNamespace(t *testing.T) {
	ctx := context.Background()
	in, _, runtime := schedulerRuntimeBirth(t)
	pass, err := BeginOwnedRallyPass(ctx, in, "other-rally", []string{"unit:settler"}, runtime.Body.TargetTileID, retail.GoalStrengthObservation{})
	if err != nil {
		t.Fatal(err)
	}
	transition, err := PrepareOwnedRallyPassCheckpoint(ctx, in, pass)
	if err != nil {
		t.Fatal(err)
	}
	withPass := in
	withPass.Work = &transition.Next
	// Raw merge deliberately bypasses policy preparation: final shared resource
	// gate must still reject a second owner of the exact physical cohort.
	combined := schedulerRawDraft(t, withPass, runtime)
	if _, err := NewControllerWorkBatch(ctx, combined); err == nil {
		t.Fatal("scheduler and rally reserved the same source agent/unit")
	}
}
