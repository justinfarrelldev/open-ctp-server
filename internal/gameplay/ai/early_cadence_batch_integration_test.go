package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Production batch must apply the SAME domain checks as the semantic planner.
// Fixed source old NEXT_G/58/100/Z at turn76: the current government differs,
// so raw work cannot skip its callback as a no-command transition.
func TestEarlyCadenceBatchRejectsRawUnproducedPhaseSkip(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	input := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(ctx, input, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, input, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil || step.Work == nil {
		t.Fatal(err)
	}
	staged := input
	staged.Work = &step.Work.Next
	memory, err := StrategicCheckpointFromWork(ctx, staged)
	if err != nil {
		t.Fatal(err)
	}
	memory.Pending = nil
	memory.Phase = EarlyCadencePublicWorks
	memory.Completed = []earlyCadenceCompletion{{Phase: EarlyCadenceGovernment, Revision: input.Projection.Revision, Sequence: input.EventSequence}}
	raw, err := json.Marshal(memory)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	forged, err := prepareControllerComponentWork(input, root, strategicCheckpointWorkKey, raw, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	batch, err := NewControllerWorkBatch(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if err = batch.Append(ctx, forged); err == nil {
		t.Fatal("production batch accepted unproduced source phase skip")
	}
}

func TestEarlyCadenceBatchValidatesOriginalComponentBeforeUnrelatedWork(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	input := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(ctx, input, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, input, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	if err = json.Unmarshal(step.Work.Next.Data, &root); err != nil {
		t.Fatal(err)
	}
	root[strategicCheckpointWorkKey] = json.RawMessage(`{"schema":"future"}`)
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	work, err := engine.NewAIPlayerWork(input.Projection.ViewerPlayerID, input.Projection.Turn, 1, raw)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &work
	if _, err := NewControllerWorkBatch(ctx, input); err == nil {
		t.Fatal("malformed original strategic memory laundered by generic batch")
	}
}
