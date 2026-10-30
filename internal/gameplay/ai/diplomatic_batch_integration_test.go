package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestDiplomaticBatchAuthenticatesOriginalComponentStructure(t *testing.T) {
	ctx := context.Background()
	p := diplomaticRuntimeProgram(t)
	in := diplomaticRuntimeInput(p)
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	root[diplomaticRuntimeWorkKey] = json.RawMessage(`{"data":"","sha256":"invalid"}`)
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	work, err := engine.NewAIPlayerWork(in.Identity().PlayerID, in.Projection.Turn, 1, raw)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work
	if _, err := NewControllerWorkBatch(ctx, in); err == nil {
		t.Fatal("malformed original diplomatic component bypassed root validation")
	}
}

func TestDiplomaticBatchRejectsRawPersonalityRebinding(t *testing.T) {
	ctx := context.Background()
	p := diplomaticRuntimeProgram(t)
	in := diplomaticRuntimeInput(p)
	memory, err := NewDiplomaticRuntime(ctx, in, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := PrepareDiplomaticCheckpoint(ctx, in, p, memory)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &initial.Next
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	forged := memory.Snapshot()
	forged.PersonalityID = "REBOUND"
	raw, err := json.Marshal(forged)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	transition, err := prepareControllerComponentWork(in, root, diplomaticRuntimeWorkKey, raw, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, transition); err == nil {
		t.Fatal("raw diplomatic source personality rebound through batch")
	}
}
