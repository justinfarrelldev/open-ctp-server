package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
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

func TestSliderExecutionPublication(t *testing.T) {
	ctx, owner := context.Background(), batchowner.Locked()
	root := nativeSliderFixture(t)
	root.Generation = &engine.GenerationMetadata{GeneratorVersion: "predecessor"}
	root.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
	root.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
	frontier, err := engine.PrepareBatchStateSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := newMockService(t)
	var writer engine.LockedActorWriter
	var sequence engine.BatchSnapshotSequence
	// Exact BeginSliders publishes the section-bearing predecessor. Changed
	// fog then forces the real SliderSearch submission through its factory.
	for _, changed := range []bool{false, true} {
		read, err := frontier.ReadOwned()
		if err != nil {
			t.Fatal(err)
		}
		prior, err := frontier.StorageWorld()
		if err != nil {
			t.Fatal(err)
		}
		before := prior.Bytes()
		actor := read.Phase.ActivePlayerOrder[read.Phase.ActivePlayerIndex]
		fog, pin := read.Fog, read.Rules
		var retained *engine.State
		plan, err := writer.DecideLockedNativeIntentWithBinding(ctx, owner, frontier, read, actor, svc.sources, ai.ChooseLockedNativeIntent, func(ctx context.Context, b engine.LockedNativePolicyBinding) engine.ProjectedNativePolicy {
			policy := projectedNativePolicyForBinding(ctx, b)
			return func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
				if !changed || req.IsNativeSourceReadPlan() || req.SourceCallback.Callback != engine.NativeSourceCallbackSliderSearch {
					t.Fatalf("unexpected factory: changed=%v callback=%v", changed, req.SourceCallback)
				}
				retained = &actual
				if actual.Cities[1].OwnerID == actor {
					t.Fatal("fixture needs a foreign city")
				}
				actual.Generation.GeneratorVersion = "accepted"
				actual.Cities[1].Name = "foreign city"
				return policy(actual, req)
			}
		})
		if err != nil || plan.Command == nil || plan.Command.Type != engine.CommandSetSocialPolicy {
			t.Fatalf("plan changed=%v: %v", changed, err)
		}
		if changed {
			fog = nil
		}
		var pub engine.LockedParticipantPublication
		next, _, _, err := pub.ApplyLocked(ctx, owner, plan.Decision, fog, *plan.Command, pin, svc.sources, func(engine.AIEvidenceRequest) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if changed && (retained == nil || next.Generation.GeneratorVersion != "accepted" || next.Cities[1].Name != "foreign city") {
			t.Fatal("execution factory writes missing")
		}
		want, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		snap, err := pub.PrepareObserved(&sequence, next.Fog)
		if err != nil {
			t.Fatal(err)
		}
		world, published, err := snap.PublicationWorldFrom(frontier)
		if err != nil || published == nil {
			t.Fatal("no publication", err)
		}
		// Section identities are engine-private. Check the journal directly:
		// otherwise making both submissions cold could mask this regression.
		sections := reflect.ValueOf(published.Frontier()).Elem().FieldByName("sections")
		if changed {
			old := reflect.ValueOf(frontier).Elem().FieldByName("sections").MapRange()
			for old.Next() {
				if next := sections.MapIndex(old.Key()); next.IsValid() && next.Pointer() == old.Value().Pointer() {
					t.Fatalf("escaped execution inherited %s", old.Key().String())
				}
			}
		} else {
			for _, name := range []string{"generation", "rules", "retail_rng", "topology", "native_good_values", "cities", "nations"} {
				if !sections.MapIndex(reflect.ValueOf(name)).IsValid() {
					t.Fatalf("exact slider publication did not seed %s", name)
				}
			}
		}
		if retained != nil {
			retained.Generation.GeneratorVersion = "retained"
			retained.Cities[1].Name = "retained"
			*retained.Nations[0].Workday++
			retained.Tiles[0].ID = "retained"
			retained.Rules.Definitions[0] = '!'
			retained.NativeGoodValues.Values[0].Value++
			retained.RetailRNG.Calls++
			retained.Topology.Width++
		}
		for _, c := range []struct {
			name     string
			snapshot *engine.BatchStateSnapshot
			raw      []byte
		}{{"predecessor", frontier, before}, {"successor", published.Frontier(), want}} {
			actual, e := c.snapshot.ReadOwned()
			if e != nil {
				t.Fatal(e)
			}
			expected, e := engine.DecodeCanonicalStateJSON(c.raw)
			if e != nil || !reflect.DeepEqual(actual, expected) {
				t.Fatalf("changed=%v typed %s differs from cold: %v", changed, c.name, e)
			}
		}
		if !bytes.Equal(world.Bytes(), want) || !bytes.Equal(prior.Bytes(), before) {
			t.Fatalf("changed=%v published bytes differ", changed)
		}
		patch, err := prior.PatchJSON(world)
		if err != nil {
			t.Fatal(err)
		}
		oldRows, err := stateparts.Split(before)
		if err != nil {
			t.Fatal(err)
		}
		newRows, err := stateparts.Split(want)
		if err != nil {
			t.Fatal(err)
		}
		coldPatch, err := json.Marshal(stateparts.Diff(oldRows, newRows))
		if err != nil || !bytes.Equal(patch, coldPatch) {
			t.Fatalf("changed=%v SQL patch differs: %v", changed, err)
		}
		frontier = published.Frontier()
	}
}

// A substitute noop with work takes the legacy raw-state progress route. Even
// a factory that rejects the request can retain the arguments indefinitely.
func TestRejectedSliderExecutionCannotExposePredecessor(t *testing.T) {
	ctx, owner := context.Background(), batchowner.Locked()
	root := nativeSliderFixture(t)
	root.Generation = &engine.GenerationMetadata{GeneratorVersion: "setup"}
	frontier, err := engine.PrepareBatchStateSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	read, err := frontier.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	fog, pin := read.Fog, read.Rules
	svc, _ := newMockService(t)
	var writer engine.LockedActorWriter
	var retained *engine.State
	rejected := errors.New("factory rejected substitute")
	plan, err := writer.DecideLockedNativeIntentWithBinding(ctx, owner, frontier, read, read.Phase.ActivePlayerOrder[read.Phase.ActivePlayerIndex], svc.sources, ai.ChooseLockedNativeIntent, func(context.Context, engine.LockedNativePolicyBinding) engine.ProjectedNativePolicy {
		return func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
			retained = &actual
			return nil, rejected
		}
	})
	if err != nil || plan.Command == nil {
		t.Fatal(err)
	}
	if _, ok := plan.Decision.GatewayAdmission(owner); !ok {
		t.Fatal("substitution test requires a detached gateway offer")
	}
	cmd := *plan.Command
	cmd.Type = engine.CommandNoop
	cmd.Payload = []byte(`{}`)
	_, _, _, err = plan.Decision.ApplyLocked(ctx, owner, fog, cmd, pin, engine.WithGatewayEvidence(batchowner.Submitting(), svc.sources, nil), nil)
	if retained == nil || !errors.Is(err, rejected) {
		t.Fatalf("factory not reached: %v", err)
	}
	retained.Generation.GeneratorVersion = "retained"
	retained.Cities[1].Name = "retained"
	actual, err := frontier.ReadOwned()
	if err != nil || actual.Generation.GeneratorVersion != "setup" || actual.Cities[1].Name == "retained" {
		t.Fatal("execution exposed raw predecessor", err)
	}
}

func TestCapturedDirectGatewayAdmission(t *testing.T) {
	root := countryPG97(t)
	frontier, err := engine.PrepareBatchStateSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := frontier.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	ctx, owner := context.Background(), batchowner.Locked()
	for _, mode := range []string{"exact", "changed fog", "stale work", "verifier rejection", "compatibility raw read"} {
		t.Run(mode, func(t *testing.T) {
			read, err := frontier.ReadOwned()
			if err != nil {
				t.Fatal(err)
			}
			svc, _ := newMockService(t)
			var writer engine.LockedActorWriter
			sources := engine.WithLockedMapProjector(svc.sources, visibility.LockedMapProjector(), ai.ChooseLockedMap)
			actor := read.Phase.ActivePlayerOrder[read.Phase.ActivePlayerIndex]
			plan, err := writer.DecideLockedNativeIntentWithBinding(ctx, owner, frontier, read, actor, sources, ai.ChooseLockedNativeIntent, projectedNativePolicyForBinding)
			if err != nil {
				t.Fatal(err)
			}
			admission, ok := plan.Decision.GatewayAdmission(owner)
			if !ok || admission.Revision != 97 {
				t.Fatal("no scoped admission")
			}
			admission.Phase.ActivePlayerOrder[admission.Phase.ActivePlayerIndex] = "not-authoritative"
			admission.Players[0].Controller = "not-authoritative"
			admission.GameID++
			copyDecision := *plan.Decision
			if mode == "compatibility raw read" {
				raw, err := copyDecision.PreCommandRoot(owner)
				if err != nil {
					t.Fatal(err)
				}
				raw.Cities[0].Name = "raw read"
				other, err := plan.Decision.PreCommandRoot(owner)
				if err != nil || other.Cities[0].Name != "raw read" {
					t.Fatal("separate materializations", err)
				}
				submit := svc.sources
				submit.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { raw.Cities[0].Name = "verifier mutation"; return nil }
				next, _, _, err := plan.Decision.ApplyLocked(ctx, owner, raw.Fog, *plan.Command, raw.Rules, submit, nil)
				if err != nil || next.Cities[0].Name != "verifier mutation" {
					t.Fatal("lost unrestricted verifier write", err)
				}
			} else {
				sight, err := visibility.ReadLockedCommandSight(owner, plan.Decision)
				if err != nil {
					t.Fatal(err)
				}
				fog := sight.Fog()
				cmd := *plan.Command
				calls := 0
				denied := errors.New("SQL evidence rejected")
				verifier := func(engine.AIEvidenceRequest) error {
					calls++
					if mode == "verifier rejection" {
						return denied
					}
					return nil
				}
				submit := engine.WithGatewayEvidence(batchowner.Submitting(), svc.sources, verifier)
				if mode == "changed fog" {
					visible := engine.FogSightByPlayer(prior)
					hidden := false
					for _, r := range fog {
						if r.River != nil && !visible[r.PlayerID][r.TileID] {
							*r.River = !*r.River
							hidden = true
							break
						}
					}
					if !hidden {
						t.Fatal("capture requires a nested hidden row")
					}
				}
				if mode == "stale work" {
					cmd.AI.ExpectedSequence++
				}
				next, events, result, err := plan.Decision.ApplyLocked(ctx, owner, fog, cmd, root.Rules, submit, nil)
				switch mode {
				case "changed fog", "exact":
					cold := prior
					cold.Fog = fog
					coldSvc, _ := newMockService(t)
					src := coldSvc.sources
					src.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return nil }
					want, ev, res, e := engine.ApplyProjectedNativeCommand(ctx, cold, cmd, cold.Rules, src, nil, projectedNativePolicy(ctx, cold))
					if e != nil || err != nil || calls != 1 || !reflect.DeepEqual(next, want) || !reflect.DeepEqual(events, ev) || !reflect.DeepEqual(result, res) {
						t.Fatalf("cold parity at %s: cold=%v gateway=%v verifier=%d eventsEqual=%t resultEqual=%t", mode, e, err, calls, reflect.DeepEqual(events, ev), reflect.DeepEqual(result, res))
					}
				case "stale work":
					if err == nil || calls != 0 || len(events) != 0 || next.Revision != 0 {
						t.Fatal("stale work", err, calls)
					}
				case "verifier rejection":
					if !errors.Is(err, denied) || calls != 1 || len(events) != 0 || next.Revision != 0 {
						t.Fatal("verification", err, calls)
					}
				}
				if _, err := copyDecision.PreCommandRoot(owner); !errors.Is(err, engine.ErrNativeSourceFrameUnavailable) {
					t.Fatal("consumed copy exposed original", err)
				}
			}
			after, err := frontier.ReadOwned()
			if err != nil || !reflect.DeepEqual(after, prior) {
				t.Fatal("changed predecessor", err)
			}
		})
	}
}
