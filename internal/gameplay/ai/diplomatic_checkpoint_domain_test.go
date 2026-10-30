package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestDiplomaticDomainRejectsRawRebindingAndDerivedStateForgeryWithoutProgram(t *testing.T) {
	ctx := context.Background()
	p := diplomaticRuntimeProgram(t)
	in := diplomaticRuntimeInput(p)
	m, err := NewDiplomaticRuntime(ctx, in, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := PrepareDiplomaticCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	next := in
	next.Work = &tr.Next
	before, _ := controllerWorkRoot(ctx, in)
	after, _ := controllerWorkRoot(ctx, next)
	if err := validateDiplomaticControllerRoot(ctx, next, after); err != nil {
		t.Fatal(err)
	}
	if err := validateDiplomaticControllerDraft(ctx, in, before, next, after); err != nil {
		t.Fatal(err)
	}
	prior := next
	for _, kind := range []string{"personality", "derived"} {
		forged := m.Snapshot()
		if kind == "personality" {
			forged.PersonalityID = "REBOUND"
		} else {
			forged.Results = []engine.AIDiplomaticObservation{{Kind: "responded"}}
		}
		raw, _ := json.Marshal(forged)
		root, _ := controllerWorkRoot(ctx, prior)
		update, err := prepareControllerComponentWork(prior, root, diplomaticRuntimeWorkKey, raw, func() string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }())
		if err != nil {
			t.Fatal(err)
		}
		candidate := prior
		candidate.Work = &update.Next
		after, _ := controllerWorkRoot(ctx, candidate)
		before, _ = controllerWorkRoot(ctx, prior)
		if err := validateDiplomaticControllerDraft(ctx, prior, before, candidate, after); err == nil {
			t.Fatal("raw diplomacy laundered", kind)
		}
	}
}
