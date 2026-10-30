package ai

import (
	"context"
	"testing"
)

func TestDiplomaticCheckpointOwnsCanonicalStateAndRejectsRebind(t *testing.T) {
	ctx := context.Background()
	p := diplomaticRuntimeProgram(t)
	input := diplomaticRuntimeInput(p)
	m, err := NewDiplomaticRuntime(ctx, input, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := PrepareDiplomaticCheckpoint(ctx, input, p, m)
	if err != nil {
		t.Fatal(err)
	}
	input.Work = &tr.Next
	restored, err := DiplomaticRuntimeFromWork(ctx, input, p)
	if err != nil || restored == nil {
		t.Fatal(err)
	}
	input.Projection.ViewerPlayerID = "foreign"
	if _, err := DiplomaticRuntimeFromWork(ctx, input, p); err == nil {
		t.Fatal("foreign rebound")
	}
}
