package service

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
	"testing"
)

func TestFrontierSliderConsumesPlannedIntentWithoutRechoosing(t *testing.T) {
	root := nativeSliderFixture(t)
	root.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
	root.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
	f, err := engine.PrepareBatchStateSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	read, err := f.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	actor := read.Phase.ActivePlayerOrder[read.Phase.ActivePlayerIndex]
	fog, pin := read.Fog, read.Rules
	svc, _ := newMockService(t)
	ctx := context.Background()
	owner := batchowner.Locked()
	var w engine.LockedActorWriter
	calls := 0
	p, err := w.DecideLockedNativeIntentWithBinding(ctx, owner, f, read, actor, svc.sources, func(in engine.LockedNativeDecisionInput) (engine.LockedNativeIntent, bool, error) {
		if in.Callback.Callback == engine.NativeSourceCallbackBeginSliders {
			calls++
		}
		if calls > 1 {
			t.Fatalf("called chooser again at %v", in.Callback)
		}
		return ai.ChooseLockedNativeIntent(in)
	}, func(ctx context.Context, binding engine.LockedNativePolicyBinding) engine.ProjectedNativePolicy {
		policy := projectedNativePolicyForBinding(ctx, binding)
		return func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
			if req.SourceCallback != nil && req.SourceCallback.Callback == engine.NativeSourceCallbackBeginSliders {
				t.Fatal("exact owned slider intent reached State-taking fallback")
			}
			return policy(actual, req)
		}
	})
	if err != nil || p.Command == nil {
		t.Fatal(err)
	}
	next, _, _, err := p.Decision.ApplyLocked(ctx, owner, fog, *p.Command, pin, svc.sources, func(engine.AIEvidenceRequest) error { return nil })
	if err != nil || calls != 1 || next.Revision != root.Revision+1 {
		t.Fatalf("calls %d revision %d err %v", calls, next.Revision, err)
	}
}
