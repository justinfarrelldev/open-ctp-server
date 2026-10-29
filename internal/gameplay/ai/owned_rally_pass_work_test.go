package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func ownedRallyPassDraft(t *testing.T) (ControllerInput, *OwnedRallyPass) {
	t.Helper()
	ctx := context.Background()
	in := ownedRallyPassInput(t, ownedCarrierTaskState(t))
	p, err := BeginOwnedRallyPass(ctx, in, "goal-rally", []string{"army:deck", "army:flight"}, "home", retail.GoalStrengthObservation{Known: true})
	if err != nil {
		t.Fatal(err)
	}
	step, err := NextOwnedRallyPassCommand(ctx, in, *p, nil)
	if err != nil || step.Command == nil {
		t.Fatal("native group body did not begin", err)
	}
	work, err := PrepareOwnedRallyPassCheckpoint(ctx, in, step.Next)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	return in, step.Next
}
func TestOwnedRallyPassCannotClearLiveBodiesAndOwnsMutableOutputs(t *testing.T) {
	ctx := context.Background()
	in, p := ownedRallyPassDraft(t)
	if _, err := PrepareOwnedRallyPassCheckpoint(ctx, in, nil); err == nil {
		t.Fatal("live physical source body cleared before commands")
	}
	step, err := NextOwnedRallyPassCommand(ctx, in, *p, nil)
	if err != nil {
		t.Fatal(err)
	}
	step.Next.Slots[0].UnitIDs[0] = "changed"
	step.Next.Group.Transfers[0] = "changed"
	step.Next.Protocol.Order[0] = "changed"
	if p.Slots[0].UnitIDs[0] == "changed" || p.Group.Transfers[0] == "changed" || p.Protocol.Order[0] == "changed" {
		t.Fatal("planning outputs alias saved native roster/body/protocol")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := OwnedRallyPassFromWork(cancelled, in); err == nil {
		t.Fatal("cancelled source reload accepted")
	}
	if _, err := NextOwnedRallyPassCommand(cancelled, in, *p, nil); err == nil {
		t.Fatal("cancelled body emitted command")
	}
}
func TestOwnedRallyPassReservesOriginalMembersAgainstIndependentTaskBodies(t *testing.T) {
	ctx := context.Background()
	in, pass := ownedRallyPassDraft(t)
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	independent, err := BeginOwnedRallyGroup(ctx, in, "unrelated-group", "army:deck", "army:flight")
	if err != nil || independent.Group == nil {
		t.Fatal(err)
	}
	work, err := PrepareOwnedRallyGroupCheckpoint(ctx, batch.Input(), independent.Group)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err != nil {
		return
	}
	if _, err := batch.Checkpoint(ctx); err == nil {
		t.Fatalf("production source pass failed to reserve original members: %+v", pass.OriginalSlots)
	}
}
func TestOwnedRallyPassRawTombstoneCannotForgeGeneration(t *testing.T) {
	ctx := context.Background()
	in := ownedRallyPassInput(t, ownedCarrierTaskState(t))
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(ownedRallyPassWork{Schema: ownedRallyPassWorkVersion, Identity: in.Identity(), Generation: 99})
	hash := sha256.Sum256(data)
	raw, err := prepareControllerComponentWork(in, root, ownedRallyPassWorkKey, data, hex.EncodeToString(hash[:]))
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, raw); err == nil {
		t.Fatal("raw nil mission digest forged native generation highwater without source birth")
	}
}
func TestOwnedRallyPassBatchRejectsOpaqueUnprovedAliasesAndRawTaskRebinding(t *testing.T) {
	ctx := context.Background()
	in, p := ownedRallyPassDraft(t)
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	malformed, err := cloneOwnedRallyPass(*p)
	if err != nil {
		t.Fatal(err)
	}
	malformed.Slots[0].AgentID = "army:unproved"
	data, _ := json.Marshal(ownedRallyPassWork{Schema: ownedRallyPassWorkVersion, Identity: in.Identity(), Generation: p.Generation, Pass: &malformed})
	hash := sha256.Sum256(data)
	raw, err := prepareControllerComponentWork(in, root, ownedRallyPassWorkKey, data, hex.EncodeToString(hash[:]))
	if err != nil {
		t.Fatal(err)
	}
	forged := in
	forged.Work = &raw.Next
	if _, err := NewControllerWorkBatch(ctx, forged); err == nil {
		t.Fatal("opaque digest laundered initial source alias without actual merge history")
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := cloneOwnedRallyPass(*p)
	if err != nil {
		t.Fatal(err)
	}
	changed.Needed = retail.GoalStrengthObservation{Known: true, Strength: retail.Strength{Value: 999}}
	root, err = controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	data, _ = json.Marshal(ownedRallyPassWork{Schema: ownedRallyPassWorkVersion, Identity: in.Identity(), Generation: p.Generation, Pass: &changed})
	hash = sha256.Sum256(data)
	raw, err = prepareControllerComponentWork(in, root, ownedRallyPassWorkKey, data, hex.EncodeToString(hash[:]))
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, raw); err == nil {
		t.Fatal("raw private-work CAS rebound native parent need without source transition")
	}
}
