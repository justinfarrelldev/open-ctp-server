package ai

import (
	"context"
	"testing"
)

// Governor::PercentUnbuilt reads LAST assessed demand, debited only by actual
// accepted insertions. Capture cannot accept a competing arbitrary demand DTO.
func TestStrategicDemandCacheOnlyCapturesSavedResolvedCurrentLedger(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorLedgerDraft(t)
	if _, known, err := CaptureStrategicDemand(ctx, in); err != nil || known {
		t.Fatal("unsaved supplied draft became source cache", err)
	}
	transition, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, ledger)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &transition.Next
	if _, known, err := CaptureStrategicDemand(ctx, in); err != nil || known {
		t.Fatal("pending unaccepted request became demand boundary", err)
	}
	in.EventSequence++
	in.Projection.Revision++
	consumed, err := ReplayGovernorBuildHistory(ctx, in, *ledger, governorPendingPage(in, ledger))
	if err != nil {
		t.Fatal(err)
	}
	transition, err = PrepareGovernorBuildLedgerCheckpoint(ctx, in, &consumed)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &transition.Next
	cache, known, err := CaptureStrategicDemand(ctx, in)
	if err != nil || !known || cache.Defense.Desired != 4 || !cache.Defense.BestAvailable || cache.AssessedTurn != ledger.CreatedTurn {
		t.Fatalf("actual ledger capture %+v/%v/%v", cache, known, err)
	}
	raw, hash, err := EncodeStrategicDemand(ctx, cache)
	if err != nil {
		t.Fatal(err)
	}
	in.Projection.Turn++ // native Next before fresh ComputeDesiredUnits reads OLD cache.
	restored, err := DecodeStrategicDemand(ctx, raw, hash, in)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Defense.Desired != 4 || restored.Ranged.BestAvailable || restored.Ranged.Maximum != 0 {
		t.Fatal("restart recomputed historical demand", restored)
	}
	in.Projection.ViewerPlayerID = "foreign"
	if _, err := DecodeStrategicDemand(ctx, raw, hash, in); err == nil {
		t.Fatal("foreign demand restored")
	}
}
