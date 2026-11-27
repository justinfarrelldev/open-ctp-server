package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
)

func TestLockedNativeIntentFallsBackAtActualCallback(t *testing.T) {
	ctx := context.Background()
	root := nativeSliderFixture(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	svc, _ := newMockService(t)
	basePolicy := projectedNativePolicy(ctx, root)
	wantErr := errors.New("slider fallback rejected")
	for _, tc := range []struct {
		name   string
		reject bool
	}{{"successful fallback", false}, {"rejected fallback", true}} {
		t.Run(tc.name, func(t *testing.T) {
			var scoped, cold engine.LockedActorWriter
			calls := 0
			choose := func(in engine.LockedNativeDecisionInput) (engine.LockedNativeIntent, bool, error) {
				if in.Callback.Callback != engine.NativeSourceCallbackBeginSliders {
					t.Fatalf("wrong detached callback: %+v", in.Callback)
				}
				calls++
				return engine.LockedNativeIntent{}, false, nil
			}
			run := func(locked bool) (engine.LockedNativePlan, error, []engine.NativeSourceCallbackReference) {
				var seen []engine.NativeSourceCallbackReference
				fallback := func(context.Context, engine.State) engine.ProjectedNativePolicy {
					return func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
						seen = append(seen, *req.SourceCallback)
						if tc.reject {
							return nil, wantErr
						}
						return basePolicy(actual, req)
					}
				}
				if locked {
					p, e := scoped.DecideLockedNativeIntent(ctx, batchowner.Locked(), nil, root, actor, svc.sources, choose, fallback)
					return p, e, seen
				}
				p, e := cold.DecideLockedNativeCommand(ctx, batchowner.Locked(), nil, root, actor, svc.sources, fallback)
				return p, e, seen
			}
			a, e, seen := run(true)
			b, f, expected := run(false)
			if tc.reject {
				if !errors.Is(e, wantErr) || !errors.Is(f, wantErr) {
					t.Fatalf("got %v, cold %v", e, f)
				}
			} else if e != nil || f != nil || a.Command == nil || !reflect.DeepEqual(a.Command, b.Command) {
				t.Fatalf("got %v/%v, cold %v/%v", a.Command, e, b.Command, f)
			}
			if calls != 1 || len(seen) != 1 || !reflect.DeepEqual(seen, expected) {
				t.Fatalf("restarted or moved fallback: chooser %d, got %+v, cold %+v", calls, seen, expected)
			}
		})
	}
}

func TestLockedNativeIntentConsumesCopiedDecisionOnlyOnce(t *testing.T) {
	ctx := context.Background()
	root := nativeSliderFixture(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	svc, _ := newMockService(t)
	var writer engine.LockedActorWriter
	p, err := writer.DecideLockedNativeIntent(ctx, batchowner.Locked(), nil, root, actor, svc.sources, ai.ChooseLockedNativeIntent, projectedNativePolicy)
	if err != nil || p.Decision == nil || p.Command == nil {
		t.Fatalf("plan: %v", err)
	}
	copy := *p.Decision
	cmd := *p.Command
	cmd.AI = nil // reject without publishing, but consume even the copied handle
	if _, _, _, err := p.Decision.ApplyLocked(ctx, batchowner.Locked(), root.Fog, cmd, root.Rules, svc.sources, nil); err == nil {
		t.Fatal("admitted missing work")
	}
	if _, err := copy.PreCommandRoot(batchowner.Locked()); !errors.Is(err, engine.ErrNativeSourceFrameUnavailable) {
		t.Fatalf("copied root after reject: %v", err)
	}
	if _, _, _, err := copy.ApplyLocked(ctx, batchowner.Locked(), root.Fog, *p.Command, root.Rules, svc.sources, nil); !errors.Is(err, engine.ErrNativeSourceFrameUnavailable) {
		t.Fatalf("copied intent after reject: %v", err)
	}
}

func TestLockedNativeIntentDoesNotReopenAfterKnownNoneFallback(t *testing.T) {
	ctx := context.Background()
	root := countryPG97(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	var scoped, cold engine.LockedActorWriter
	calls := 0
	choose := func(in engine.LockedNativeDecisionInput) (engine.LockedNativeIntent, bool, error) {
		calls++
		if in.Callback.Callback != engine.NativeSourceCallbackGovernment {
			t.Fatalf("reopened detached path after State fallback: %+v", in.Callback)
		}
		return engine.LockedNativeIntent{}, false, nil
	}
	type observation struct {
		Ref                  engine.NativeSourceCallbackReference
		Consumed, NextSerial uint64
		RNG                  any
	}
	run := func(useIntent bool) (engine.LockedNativePlan, []observation, error) {
		var trace []observation
		fallback := func(ctx context.Context, state engine.State) engine.ProjectedNativePolicy {
			policy := projectedNativePolicy(ctx, state)
			return func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
				e := actual.NativeSourceTurn.Events
				trace = append(trace, observation{*req.SourceCallback, e.Consumed, e.NextSerial, *actual.RetailRNG})
				return policy(actual, req)
			}
		}
		if useIntent {
			p, e := scoped.DecideLockedNativeIntent(ctx, batchowner.Locked(), nil, root, actor, engine.Sources{}, choose, fallback)
			return p, trace, e
		}
		p, e := cold.DecideLockedNativeCommand(ctx, batchowner.Locked(), nil, root, actor, engine.Sources{}, fallback)
		return p, trace, e
	}
	a, observed, got := run(true)
	b, expected, want := run(false)
	if got != nil || want != nil || a.Command == nil || !reflect.DeepEqual(a.Command, b.Command) || calls != 1 || len(observed) < 2 || !reflect.DeepEqual(observed, expected) {
		t.Fatalf("known-none continuation changed: chooser %d, fallback lengths %d/%d, errors %v/%v", calls, len(observed), len(expected), got, want)
	}
}

func TestLockedNativeIntentSupportedPlanDoesNotLendRoot(t *testing.T) {
	ctx := context.Background()
	root := nativeSliderFixture(t)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	var w engine.LockedActorWriter
	fallback := func(context.Context, engine.State) engine.ProjectedNativePolicy {
		t.Fatal("supported slider lent its canonical root")
		return nil
	}
	p, e := w.DecideLockedNativeIntent(ctx, batchowner.Locked(), nil, root, actor, engine.Sources{}, ai.ChooseLockedNativeIntent, fallback)
	if e != nil || p.Command == nil || p.Command.ID == "" {
		t.Fatalf("plan %v, %v", p.Command, e)
	}
}

func TestLockedNativeIntentDropsOfferAfterFogChangeOrUnrestrictedVerifier(t *testing.T) {
	ctx := context.Background()
	for _, hook := range []bool{false, true} {
		root := nativeSliderFixture(t)
		if hook {
			root.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
			root.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
		}
		actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
		svc, _ := newMockService(t)
		var w engine.LockedActorWriter
		calls, cold := 0, 0
		fallback := func(ctx context.Context, state engine.State) engine.ProjectedNativePolicy {
			next := projectedNativePolicy(ctx, state)
			return func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
				if req.SourceCallback.Callback == engine.NativeSourceCallbackBeginSliders {
					cold++
				}
				return next(actual, req)
			}
		}
		p, err := w.DecideLockedNativeIntent(ctx, batchowner.Locked(), nil, root, actor, svc.sources, func(in engine.LockedNativeDecisionInput) (engine.LockedNativeIntent, bool, error) {
			calls++
			return ai.ChooseLockedNativeIntent(in)
		}, fallback)
		if err != nil || p.Command == nil || calls != 1 {
			t.Fatalf("detached plan %v / calls %d", err, calls)
		}
		sources := svc.sources
		fog := root.Fog
		seenVerifier := false
		if hook {
			sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { seenVerifier = true; root.Tiles[0].ID = ""; return nil }
		} else {
			fog = []engine.FogObservation{{MapOverlays: &engine.NativeMapOverlaySnapshot{}}}
		}
		_, _, _, err = p.Decision.ApplyLocked(ctx, batchowner.Locked(), fog, *p.Command, root.Rules, sources, nil)
		if calls != 1 || seenVerifier != hook || err == nil || !hook && (err.Error() != "invalid source map overlay snapshot" || cold != 0) {
			t.Fatalf("retained intent after gap: error %v, chooser %d, cold %d, verifier %v", err, calls, cold, seenVerifier)
		}
	}
}

func TestLockedNativeCompatibilityConstructorReceivesOwnedRoot(t *testing.T) {
	for _, tc := range []string{"overlapping slices", "interior pointer", "local monotonic timestamp"} {
		t.Run(tc, func(t *testing.T) {
			root := nativeSliderFixture(t)
			city, nation := &root.Cities[0], &root.Nations[0]
			stamp := time.Now()
			switch tc {
			case "overlapping slices":
				ids := []string{"t0", "good"}
				city.WorkedTileIDs, city.Goods = ids[:1], ids[1:]
			case "interior pointer":
				nation.Workday = &nation.PublicWorks
			case "local monotonic timestamp":
				root.Audit.UpdatedAt = stamp
			}
			actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
			var writer engine.LockedActorWriter
			calls := 0
			plan, err := writer.DecideLockedNativeCommand(context.Background(), batchowner.Locked(), nil, root, actor, engine.Sources{}, func(ctx context.Context, raw engine.State) engine.ProjectedNativePolicy {
				calls++
				switch tc {
				case "overlapping slices":
					c := &raw.Cities[0]
					c.WorkedTileIDs[:2][1] = "changed"
					if c.Goods[0] != "changed" || city.Goods[0] != "changed" {
						t.Fatal("constructor lost overlapping backing region")
					}
				case "interior pointer":
					n := &raw.Nations[0]
					if n.Workday != &n.PublicWorks || n.Workday != &nation.PublicWorks {
						t.Fatal("constructor lost interior pointer")
					}
				case "local monotonic timestamp":
					if raw.Audit.UpdatedAt != stamp {
						t.Fatal("constructor timestamp changed")
					}
				}
				return projectedNativePolicy(ctx, raw)
			})
			if err != nil || calls != 1 || plan.Command == nil {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestLockedNativeFallbackCannotMutateFrontierRootOrReuseEscapedTrial(t *testing.T) {
	for _, route := range []string{"compatibility", "binding"} {
		t.Run(route, func(t *testing.T) {
			ctx := context.Background()
			root := nativeSliderFixture(t)
			actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
			name := root.Cities[0].Name
			frontier, err := engine.PrepareBatchStateSnapshot(root)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := frontier.ReadOwned()
			if err != nil {
				t.Fatal(err)
			}
			var writer engine.LockedActorWriter
			var planned engine.State
			var chooserCalls, fallbackCalls int
			choose := func(engine.LockedNativeDecisionInput) (engine.LockedNativeIntent, bool, error) {
				chooserCalls++
				return engine.LockedNativeIntent{}, false, nil
			}
			submissionName := name
			wrap := func(policy engine.ProjectedNativePolicy) engine.ProjectedNativePolicy {
				return func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
					if req.SourceCallback.Callback == engine.NativeSourceCallbackBeginSliders {
						fallbackCalls++
						if req.IsNativeSourceReadPlan() {
							planned = actual
							actual.Cities[0].Name = "planning factory mutation"
						} else if actual.Cities[0].Name != submissionName {
							t.Fatalf("submission reused escaped writer: %q", actual.Cities[0].Name)
						}
					}
					return policy(actual, req)
				}
			}
			fog, pin := raw.Fog, raw.Rules
			var p engine.LockedNativePlan
			if route == "compatibility" {
				submissionName = "constructor mutation"
				p, err = writer.DecideLockedNativeIntent(ctx, batchowner.Locked(), frontier, raw, actor, engine.Sources{}, choose, func(ctx context.Context, original engine.State) engine.ProjectedNativePolicy {
					if fallbackCalls == 0 {
						original.Cities[0].Name = submissionName
					}
					return wrap(projectedNativePolicy(ctx, original))
				})
			} else {
				p, err = writer.DecideLockedNativeIntentWithBinding(ctx, batchowner.Locked(), frontier, raw, actor, engine.Sources{}, choose, func(ctx context.Context, binding engine.LockedNativePolicyBinding) engine.ProjectedNativePolicy {
					return wrap(projectedNativePolicyForBinding(ctx, binding))
				})
			}
			if err != nil || p.Command == nil || chooserCalls != 1 {
				t.Fatalf("plan %v, chooser %d", err, chooserCalls)
			}
			got, err := frontier.ReadOwned()
			if err != nil || got.Cities[0].Name != name {
				t.Fatalf("constructor mutated snapshot: %q / %v", got.Cities[0].Name, err)
			}
			planned.Cities[0].Name = "retained trial mutation"
			svc, _ := newMockService(t)
			if _, _, _, err := p.Decision.ApplyLocked(ctx, batchowner.Locked(), fog, *p.Command, pin, svc.sources, nil); err != nil || chooserCalls != 1 || fallbackCalls != 2 {
				t.Fatalf("execution err=%v chooser=%d factory=%d", err, chooserCalls, fallbackCalls)
			}
		})
	}
}

func TestCapturedLockedSliderSearchDoesNotLendState(t *testing.T) {
	dir := os.Getenv("CTP_ECONOMIC_FRAME_CAPTURES")
	if dir == "" {
		t.Skip("requires PG97 economic frames")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "slider-search.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := decodeNativeFixtureState(t, raw)
	actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
	ctx := context.Background()
	var cold, owned engine.LockedActorWriter
	want, err := cold.DecideLockedNativeCommand(ctx, batchowner.Locked(), nil, root, actor, engine.Sources{}, projectedNativePolicy)
	if err != nil || want.Command == nil {
		t.Fatalf("cold slider search: %v", err)
	}
	count := 0
	choose := func(in engine.LockedNativeDecisionInput) (engine.LockedNativeIntent, bool, error) {
		count++
		if in.Callback.Callback != engine.NativeSourceCallbackSliderSearch {
			t.Fatalf("unexpected chooser input: %s", in.Callback.Callback)
		}
		return ai.ChooseLockedNativeIntent(in)
	}
	fallback := func(context.Context, engine.State) engine.ProjectedNativePolicy {
		t.Fatal("slider search lent State to fallback")
		return nil
	}
	got, err := owned.DecideLockedNativeIntent(ctx, batchowner.Locked(), nil, root, actor, engine.Sources{}, choose, fallback)
	if err != nil || count != 1 || !reflect.DeepEqual(want.Command, got.Command) {
		t.Fatalf("search differs: %d calls, got %v/%v, want %v", count, got.Command, err, want.Command)
	}
}
