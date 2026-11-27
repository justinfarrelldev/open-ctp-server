package engine

import (
	"context"
	"reflect"
	"testing"
)

// The chooser lives above engine. Exercise the internal entry here so the test
// can write through the actual post-refusal original, not a second ReadOwned.
func CheckCapturedLateRuntimeRefusal(t *testing.T, chooser LockedNativeIntentChooser, mapSources Sources) {
	t.Helper()
	ctx := context.Background()
	root := capturedBatchState(t)
	if root.Revision != 97 {
		t.Fatal("expected PG97")
	}
	frontier, err := PrepareBatchStateSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	read := func() State {
		s, e := frontier.ReadOwned()
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	prior := read()
	fork := frontier.planningFork(read())
	if len(fork.delta) != 0 {
		t.Fatal("expected fixed-point frontier")
	}
	original := fork.root
	original.Fog = read().Fog // gateway sight supplies detached fog
	actor := original.Phase.ActivePlayerOrder[original.Phase.ActivePlayerIndex]
	sources := func(p *NativeCommandPrefix) Sources {
		s := fixtureSources()
		s.lockedNativeIntent = newLockedNativeIntentRoute(original, actor, chooser, p)
		s.lockedNativeIntent.mapIntent = mapSources.mapIntent
		s.PrepareNativePolicyResult = func(State, NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
			t.Fatal("unexpected legacy factory")
			return nil, nil
		}
		s.VerifyAIEvidence = func(AIEvidenceRequest) error { return nil }
		return s
	}
	p := &NativeCommandPrefix{owned: true}
	trial, cmd, err := prepareNativeParticipantSource(ctx, original, actor, sources(nil), p, fork)
	if err != nil || cmd == nil {
		t.Fatal("planning", err)
	}
	p.after, p.expected, p.gatewayFallback = &trial, *cmd, frontier
	if !p.directGatewayOffer() || p.runtime == nil {
		t.Fatal("not a direct offer")
	}
	mismatch := *p.runtime
	mismatch.ContentHash = "mismatch"
	p.runtime = &mismatch
	cold := read()
	want, ev, res, err := applyCommandContext(ctx, &cold, *cmd, cold.Rules, sources(nil), nil, borrowedCommandRoot, nil)
	if err != nil {
		t.Fatal("cold", err)
	}
	got, events, result, err := applyCommandContext(ctx, &original, *cmd, original.Rules, sources(p), p, unchangedLockedRoot, nil)
	if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(events, ev) || !reflect.DeepEqual(result, res) {
		t.Fatal("refused entry diverged from cold command", err)
	}
	if p.after != &trial || p.resumed || p.gatewayFallback != nil {
		t.Fatal("expected late runtime refusal without consuming trial")
	}
	original.Cities[0].Name = "retained-original"
	if !reflect.DeepEqual(prior, read()) {
		t.Fatal("replaced original aliases predecessor")
	}
}
