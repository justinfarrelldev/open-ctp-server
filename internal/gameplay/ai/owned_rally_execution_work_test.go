package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestOwnedRallyExecutionProfileDoesNotMigrateLegacyMissingHistory(t *testing.T) {
	ctx := context.Background()
	in := ownedRallyPassInput(t, ownedCarrierTaskState(t))
	pass, err := BeginOwnedRallyPass(ctx, in, "legacy-rally", []string{"army:deck", "army:flight"}, "home", retail.GoalStrengthObservation{Known: true})
	if err != nil {
		t.Fatal(err)
	}
	pass.ExecutionVersion = ""
	raw, _ := json.Marshal(ownedRallyPassWork{Schema: ownedRallyPassWorkVersion, Identity: in.Identity(), Generation: pass.Generation, Pass: pass})
	if bytes.Contains(raw, []byte(`"execution_version"`)) || bytes.Contains(raw, []byte(`"disabled"`)) || bytes.Contains(raw, []byte(`"attempts"`)) {
		t.Fatal("missing legacy fields did not omit bytes")
	}
	sum := sha256.Sum256(raw)
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	work, err := prepareControllerComponentWork(in, root, ownedRallyPassWorkKey, raw, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	legacy, err := OwnedRallyPassFromWork(ctx, in)
	if err != nil || legacy == nil || legacy.ExecutionVersion != "" {
		t.Fatal("legacy absence upgraded native history", err)
	}
	step, err := NextOwnedRallyPassCommand(ctx, in, *legacy, nil)
	if err != nil || step.Next.ExecutionVersion != "" || len(step.Next.Attempts) != 0 {
		t.Fatal("legacy active task silently activated new source flags", err)
	}
	if _, err := PrepareOwnedRallyPassCheckpoint(ctx, in, step.Next); err != nil {
		t.Fatal("legacy task can no longer progress", err)
	}
	upgraded, err := cloneOwnedRallyPass(*legacy)
	if err != nil {
		t.Fatal(err)
	}
	upgraded.ExecutionVersion = OwnedRallyExecutionVersion
	if _, err := PrepareOwnedRallyPassCheckpoint(ctx, in, &upgraded); err == nil {
		t.Fatal("active legacy source execution history was rebound")
	}
}
func TestOwnedRallyExecutionFlagCannotResetFromUnprovedOpaqueDraft(t *testing.T) {
	ctx := context.Background()
	in, pass := ownedRallyPassDraft(t)
	changed, err := cloneOwnedRallyPass(*pass)
	if err != nil {
		t.Fatal(err)
	}
	changed.Slots[0].Disabled = true
	if _, err := PrepareOwnedRallyPassCheckpoint(ctx, in, &changed); err == nil {
		t.Fatal("mutable execution bit lacked source attempt/group receipt")
	}
	changed, err = cloneOwnedRallyPass(*pass)
	if err != nil {
		t.Fatal(err)
	}
	changed.ExecutionVersion = "unknown-source-execution"
	if _, err := NextOwnedRallyPassCommand(ctx, in, changed, nil); err == nil {
		t.Fatal("unsupported execution version interpreted as native flags")
	}
}
