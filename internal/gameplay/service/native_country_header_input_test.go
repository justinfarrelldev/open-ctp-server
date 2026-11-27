package service

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestNativeCountryReadinessHeader(t *testing.T) {
	s := nativeSliderFixture(t)
	h := s.NativeSourceTurn.Events.Current
	h.Callback = engine.NativeSourceCallbackBeginReadiness
	h.CallbackOrdinal--
	h.CallbackFrameGeneration--
	s.NativeSourceTurn.Generation--
	// This fixture pins sliders but no strategy readiness. The chooser must
	// preserve that policy error after reading the same ordinary forms.
	checkCountryHeader(t, s, "missing original strategy readiness")
}

func TestNativeCountryReadinessHeaderDecisions(t *testing.T) {
	for _, level := range []string{"war", "peace"} {
		t.Run(level, func(t *testing.T) {
			s := readCompressedNativeFixture(t, "testdata/native-readiness.json.gz")
			actor := s.NativeSourceTurn.Events.SelectedActor
			if err := engine.SetNativeReadinessLevel(&s, actor, level, true); err != nil {
				t.Fatal(err)
			}
			visitReadinessCallback(t, s, func(actual engine.State, req engine.NativeParticipantProgressRequest) {
				got := assertReadinessInput(t, actual, req, "")
				if level == "war" {
					none, err := engine.NewNativePolicyDecision(req, engine.NativeParticipantPolicyKnownNone, nil)
					if err != nil || !reflect.DeepEqual(got, none) {
						t.Fatalf("matching level: expected known-none, err=%v", err)
					}
					return
				}
				admission, err := got.Admission()
				if err != nil {
					t.Fatal(err)
				}
				cmd, err := admission.PlannedCommand()
				if err != nil {
					t.Fatal(err)
				}
				if cmd.Type != engine.CommandSetReadiness || cmd.ActorPlayerID != actor || string(cmd.Payload) != `{"readiness":"war"}` || cmd.AI == nil || len(cmd.AI.Next.Data) == 0 {
					t.Fatalf("expected ordinary war readiness command and next work, got %+v", cmd)
				}
			})
		})
	}
}

func TestCapturedCountryReadinessHeader(t *testing.T) {
	p := os.Getenv("CTP_READINESS_CAPTURE")
	if p == "" {
		t.Skip("requires entered readiness callback")
	}
	raw, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	checkCountryHeader(t, decodeNativeFixtureState(t, raw), "")
}
func BenchmarkCapturedReadinessInput(b *testing.B) {
	path := os.Getenv("CTP_READINESS_CAPTURE")
	if path == "" {
		b.Skip("requires entered readiness callback")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	s := decodeNativeFixtureState(b, raw)
	actor := s.NativeSourceTurn.Events.SelectedActor
	ref, err := engine.CurrentNativeSourceCallbackReference(s, actor, engine.NativeSourceCallbackBeginReadiness)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	req := engine.NativeParticipantProgressRequest{SourceCallback: &ref, Cursor: engine.NativeParticipantCursor{PlayerID: actor}}
	b.Run("full", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := nativeSourceInputFromSnapshot(ctx, s, s.AIControl.GameID, actor, &ref); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("owner", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, ok := countryHeaderFactoryInput(ctx, s, req); !ok {
				b.Fatal("unexpected fallback")
			}
		}
	})
}

func checkCountryHeader(t *testing.T, s engine.State, policyError string) {
	t.Helper()
	visitReadinessCallback(t, s, func(actual engine.State, req engine.NativeParticipantProgressRequest) {
		assertReadinessInput(t, actual, req, policyError)
	})
}

func visitReadinessCallback(t *testing.T, s engine.State, visit func(engine.State, engine.NativeParticipantProgressRequest)) {
	t.Helper()
	ctx := context.Background()
	actor := s.NativeSourceTurn.Events.SelectedActor
	stop := errors.New("checked actual readiness request")
	src := engine.Sources{Clock: fixedClock{time.Unix(0, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	policy := engine.ProjectedNativePolicy(func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
		if req.SourceCallback == nil || req.SourceCallback.Callback != engine.NativeSourceCallbackBeginReadiness {
			t.Fatal("expected entered readiness")
		}
		visit(actual, req)
		return nil, stop
	})
	_, _, err := engine.PrepareNativeParticipantSource(ctx, s, actor, policy.Sources(src))
	if !errors.Is(err, stop) {
		t.Fatal("readiness factory not entered", err)
	}
}
func assertReadinessInput(t *testing.T, s engine.State, req engine.NativeParticipantProgressRequest, policyError string) *engine.NativePolicyFactoryResult {
	t.Helper()
	ctx := context.Background()
	actor := req.Cursor.PlayerID
	full, e := nativeSourceInputFromSnapshot(ctx, s, req.GameID, actor, req.SourceCallback)
	if e != nil {
		t.Fatal(e)
	}
	in, ok := countryHeaderFactoryInput(ctx, s, req)
	if !ok || len(in.Projection.Units)+len(in.Projection.Tiles)+len(in.Projection.Cities) != 0 {
		t.Fatal("expected owner header without display world")
	}
	var forms []visibility.ActionProjection
	for _, f := range full.Projection.LegalActions {
		if f.Command == engine.CommandSetReadiness {
			forms = append(forms, f)
		}
	}
	if !reflect.DeepEqual(forms, in.Projection.LegalActions) {
		t.Fatal("ordinary readiness forms differ", forms, in.Projection.LegalActions)
	}
	want, fullErr := ai.PlanNativeParticipantFactoryResult(ctx, full, full.NativeProgram, req)
	got, gotErr := ai.PlanNativeParticipantFactoryResult(ctx, in, in.NativeProgram, req)
	if policyError != "" {
		if fullErr == nil || gotErr == nil || fullErr.Error() != policyError || gotErr.Error() != policyError {
			t.Fatalf("policy error full=%v narrow=%v", fullErr, gotErr)
		}
	} else if fullErr != nil || gotErr != nil || got == nil || !reflect.DeepEqual(want, got) {
		t.Fatalf("different readiness result: full=%v narrow=%v", fullErr, gotErr)
	}
	// Changed visible geometry can fail projection even though the chooser
	// does not consume tiles. Preserve the full reader's diagnostic.
	broken := s
	broken.Tiles = append([]engine.Tile(nil), s.Tiles...)
	visible, _ := engine.ObserverTileRows(s, actor, nil)
	for i := range broken.Tiles {
		if visible[broken.Tiles[i].ID] {
			broken.Tiles[i].Terrain = "unavailable-readiness-terrain"
			break
		}
	}
	if _, ok := countryHeaderFactoryInput(ctx, broken, req); ok {
		t.Fatal("narrowed a malformed observation")
	}
	_, fullFault := nativeSourceInputFromSnapshot(ctx, broken, req.GameID, actor, req.SourceCallback)
	_, factoryFault := projectedNativePolicy(ctx, s)(broken, req)
	if fullFault == nil || factoryFault == nil || fullFault.Error() != factoryFault.Error() {
		t.Fatalf("wrong fallback error: full=%v factory=%v", fullFault, factoryFault)
	}
	if _, ok := countryHeaderFactoryInput(struct{ context.Context }{ctx}, s, req); ok {
		t.Fatal("borrowed context used narrow path")
	}
	ref := *req.SourceCallback
	ref.FrameGeneration++
	req.SourceCallback = &ref
	if _, ok := countryHeaderFactoryInput(ctx, s, req); ok {
		t.Fatal("stale callback reference accepted")
	}
	return got
}
