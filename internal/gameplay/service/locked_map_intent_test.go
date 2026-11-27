package service

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestCapturedDetachedMapAndSliderIntent(t *testing.T) {
	ctx := context.Background()
	root := countryPG97(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	svc, _ := newMockService(t)
	_, cold, e := engine.PrepareNativeParticipantSource(ctx, root, actor, nativeParticipantSources(ctx, root, svc.sources))
	if e != nil {
		t.Fatal(e)
	}
	var writer engine.LockedActorWriter
	var callbacks []engine.NativeSourceCallbackKind
	choose := func(in engine.LockedNativeDecisionInput) (engine.LockedNativeIntent, bool, error) {
		callbacks = append(callbacks, in.Callback.Callback)
		return ai.ChooseLockedNativeIntent(in)
	}
	mapCalls := 0
	mapChoose := func(v visibility.LockedMapView, h engine.LockedNativeDecisionInput) (engine.NativeParticipantMapAnalysis, error) {
		mapCalls++
		callbacks = append(callbacks, h.Callback.Callback)
		result, err := ai.ChooseLockedMap(v, h)
		// Scribble on the actor DTO and static rule slice after choosing. Neither is authority.
		v.Projection.Tiles[0].ID = "detached"
		v.Projection.OwnNativeParticipant.PlayerID = "detached"
		v.Projection.Rules.Governments[0].ID = "detached"
		return result, err
	}
	coldCalls := 0
	p, e := writer.DecideLockedNativeIntentWithBinding(ctx, batchowner.Locked(), nil, root, actor, engine.WithLockedMapProjector(svc.sources, visibility.LockedMapProjector(), mapChoose), choose, func(ctx context.Context, b engine.LockedNativePolicyBinding) engine.ProjectedNativePolicy {
		coldCalls++
		return projectedNativePolicyForBinding(ctx, b)
	})
	if e != nil || coldCalls != 0 || cold == nil || !reflect.DeepEqual(p.Command, cold) {
		t.Fatalf("cold calls %d; choices %v; error %v", coldCalls, callbacks, e)
	}
	want := []engine.NativeSourceCallbackKind{engine.NativeSourceCallbackGovernment, engine.NativeSourceCallbackPublicWorks, engine.NativeSourceCallbackScience, engine.NativeSourceCallbackResearch, engine.NativeSourceCallbackMapAnalysis, engine.NativeSourceCallbackBeginReadiness, engine.NativeSourceCallbackBeginSliders}
	if !reflect.DeepEqual(callbacks, want) {
		t.Fatalf("planning: %v", callbacks)
	}
	next, _, _, err := p.Decision.ApplyLocked(ctx, batchowner.Locked(), root.Fog, *cold, root.Rules, svc.sources, func(engine.AIEvidenceRequest) error { return nil })
	if err != nil || next.Revision != 98 || coldCalls != 0 || mapCalls != 1 {
		t.Fatalf("rev %d, choices %v, maps %d, fallbacks %d, err %v", next.Revision, callbacks, mapCalls, coldCalls, err)
	}
	if !reflect.DeepEqual(callbacks, append(want, engine.NativeSourceCallbackSliderSearch)) {
		t.Fatalf("execution called %v", callbacks)
	}
}

func TestCapturedMapViewHiddenCityAndTreasury(t *testing.T) {
	assertCapturedMapViewHiddenCityAndTreasury(t, countryPG97(t))
}
func assertCapturedMapViewHiddenCityAndTreasury(t *testing.T, root engine.State) {
	t.Helper()
	ctx := context.Background()
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	cold := projectedNativePolicy(ctx, root)
	done := errors.New("observed actual Map")
	inspect := engine.ProjectedNativePolicy(func(actual engine.State, r engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
		if r.SourceCallback.Callback != engine.NativeSourceCallbackMapAnalysis {
			return cold(actual, r)
		}
		h := engine.LockedNativeDecisionInput{Cursor: r.Cursor, Callback: *r.SourceCallback, GameID: r.GameID, Revision: r.Revision, Sequence: r.Sequence, Turn: r.Turn, OldWork: r.OldWork, ControllerVersion: actual.AIControl.Version}
		project := visibility.LockedMapProjector()
		before, ok, err := project.Project(actual, h)
		if err != nil || !ok {
			t.Fatal("ordinary map unavailable", err)
		}
		observed := map[string]bool{}
		for _, city := range before.Projection.Cities {
			observed[city.ID] = true
		}
		changed := false
		actual.Cities = slices.Clone(actual.Cities)
		actual.Nations = slices.Clone(actual.Nations)
		for i, c := range actual.Cities {
			if c.OwnerID == actor || observed[c.ID] {
				continue
			}
			actual.Cities[i].Name = "Foreign hidden city"
			player, _ := statePlayer(actual, c.OwnerID)
			for j, n := range actual.Nations {
				if n.ID == player.NationID {
					actual.Nations[j].Gold++
					changed = true
					break
				}
			}
			break
		}
		if !changed {
			t.Fatal("capture lacks an unobserved city")
		}
		after, ok, err := project.Project(actual, h)
		if err != nil || !ok || !reflect.DeepEqual(before, after) {
			t.Fatalf("hidden change affected actor DTO: %v", err)
		}
		return nil, done
	})
	_, cmd, err := engine.PrepareNativeParticipantSource(ctx, root, actor, inspect.Sources(engine.Sources{}))
	if cmd != nil || !errors.Is(err, done) {
		t.Fatalf("unexpected first error: %v", err)
	}
}

func TestCapturedDetachedMapSubmissionInvalidation(t *testing.T) {
	for _, mode := range []string{"cancellation", "changed fog before stale work", "stale work", "chooser error"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			root := countryPG97(t)
			actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
			svc, _ := newMockService(t)
			var writer engine.LockedActorWriter
			var calls int
			stop := errors.New("Map refused")
			sources := engine.WithLockedMapProjector(svc.sources, visibility.LockedMapProjector(), func(v visibility.LockedMapView, h engine.LockedNativeDecisionInput) (engine.NativeParticipantMapAnalysis, error) {
				calls++
				if mode == "chooser error" {
					return engine.NativeParticipantMapAnalysis{}, stop
				}
				return ai.ChooseLockedMap(v, h)
			})
			plan, err := writer.DecideLockedNativeIntentWithBinding(ctx, batchowner.Locked(), nil, root, actor, sources, ai.ChooseLockedNativeIntent, projectedNativePolicyForBinding)
			if mode == "chooser error" {
				if !errors.Is(err, stop) || plan.Command != nil || calls != 1 {
					t.Fatalf("plan %+v calls %d err %v", plan.Command, calls, err)
				}
				return
			}
			if err != nil || plan.Command == nil || calls != 1 {
				t.Fatalf("plan: %v calls %d", err, calls)
			}
			fog := root.Fog
			cmd := *plan.Command
			cmd.AI.ExpectedSequence++
			if mode == "cancellation" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if mode == "changed fog before stale work" {
				fog = []engine.FogObservation{{MapOverlays: &engine.NativeMapOverlaySnapshot{}}}
			}
			trial := root
			trial.Fog = fog
			_, _, _, cold := engine.ApplyProjectedNativeCommand(ctx, trial, cmd, root.Rules, svc.sources, nil, projectedNativePolicy(ctx, trial))
			next, events, _, err := plan.Decision.ApplyLocked(ctx, batchowner.Locked(), fog, cmd, root.Rules, svc.sources, nil)
			if cold == nil || err == nil || err.Error() != cold.Error() || calls != 1 || len(events) != 0 || next.Revision != 0 {
				t.Fatalf("cold %v vs intent %v, calls %d", cold, err, calls)
			}
			if mode == "cancellation" && !errors.Is(err, context.Canceled) || mode == "changed fog before stale work" && err.Error() != "invalid source map overlay snapshot" {
				t.Fatalf("wrong first failure: %v", err)
			}
		})
	}
}
