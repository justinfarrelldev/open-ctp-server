package service

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func capturedNeutralCountry(t *testing.T) engine.State {
	t.Helper()
	path := os.Getenv("CTP_NEUTRAL_COUNTRY_CAPTURE")
	if path == "" {
		t.Skip("requires neutral country PG39 or PG73 capture")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	root := decodeNativeFixtureState(t, raw)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	if (root.Revision != 39 && root.Revision != 73) || !engine.IsBarbarianPlayer(root, actor) {
		t.Fatal("expected robot zero handoff")
	}
	return root
}
func TestCapturedLockedNeutralCountry(t *testing.T) {
	root := capturedNeutralCountry(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	ctx := context.Background()
	owner := batchowner.Locked()
	svc, _ := newMockService(t)
	sources := engine.WithLockedMapProjector(svc.sources, visibility.LockedMapProjector(), ai.ChooseLockedMap)
	var writer engine.LockedActorWriter
	kinds := []string{engine.CommandSetSocialPolicy, engine.CommandSetSocialPolicy, engine.CommandPass}
	if root.Revision == 39 {
		kinds = []string{engine.CommandSetGovernment, engine.CommandSetPublicWorksRate, engine.CommandSetResearch, engine.CommandSetSocialPolicy, engine.CommandPass}
	}
	for _, kind := range kinds {
		_, cold, err := engine.PrepareNativeParticipantSource(ctx, root, actor, nativeParticipantSources(ctx, root, svc.sources))
		if err != nil || cold == nil || cold.Type != kind {
			t.Fatal("cold chooser", err, cold)
		}
		var fallback []engine.NativeSourceCallbackKind
		plan, err := writer.DecideLockedNativeIntentWithBinding(ctx, owner, nil, root, actor, sources, ai.ChooseLockedNativeIntent, func(ctx context.Context, b engine.LockedNativePolicyBinding) engine.ProjectedNativePolicy {
			coldPolicy := projectedNativePolicyForBinding(ctx, b)
			return func(actual engine.State, r engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
				fallback = append(fallback, r.SourceCallback.Callback)
				return coldPolicy(actual, r)
			}
		})
		if err != nil || len(fallback) != 0 || !reflect.DeepEqual(plan.Command, cold) {
			t.Fatalf("revision %d: wrong offer or legacy calls=%v: %v", root.Revision, fallback, err)
		}
		next, _, _, err := plan.Decision.ApplyLocked(ctx, owner, root.Fog, *cold, root.Rules, svc.sources, func(engine.AIEvidenceRequest) error { return nil })
		// The first year's research body reaches Map outside the detached route.
		// Once the factory sees State, later callback choices on this leg must stay cold.
		var wantFallback []engine.NativeSourceCallbackKind
		if root.Revision == 41 {
			wantFallback = []engine.NativeSourceCallbackKind{engine.NativeSourceCallbackMapAnalysis, engine.NativeSourceCallbackBeginReadiness, engine.NativeSourceCallbackSliderSearch}
		}
		if err != nil || !reflect.DeepEqual(fallback, wantFallback) {
			t.Fatal("execute", root.Revision, err, fallback)
		}
		root = next
	}
}

func TestCapturedLockedNeutralMapVisibility(t *testing.T) {
	root := capturedNeutralCountry(t)
	if root.Revision != 73 {
		t.Skip("Map must occur before first body; use PG73")
	}
	assertCapturedMapViewHiddenCityAndTreasury(t, root)
}
