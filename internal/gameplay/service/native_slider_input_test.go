package service

import (
	"compress/gzip"
	"context"
	"io"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func visitCapturedSliders(t testing.TB, visit func(engine.State, engine.NativeParticipantProgressRequest)) {
	t.Helper()
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		t.Skip("requires established PG97 capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state := decodeNativeFixtureState(t, raw)
	if state.Revision != 97 {
		t.Fatalf("%s: expected PG97 capture, got revision %d", path, state.Revision)
	}
	visitSliderCallbacks(t, state, visit)
}

func decodeNativeFixtureState(t testing.TB, raw []byte) engine.State {
	t.Helper()
	state, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func visitSliderCallbacks(t testing.TB, state engine.State, visit func(engine.State, engine.NativeParticipantProgressRequest)) {
	t.Helper()
	ctx := context.Background()
	actor := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex]
	src := engine.Sources{Clock: fixedClock{time.Unix(0, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	for _, kind := range []engine.NativeSourceCallbackKind{engine.NativeSourceCallbackBeginSliders, engine.NativeSourceCallbackSliderSearch} {
		normal := projectedNativePolicy(ctx, state)
		visited := false
		chooser := engine.ProjectedNativePolicy(func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
			if ref := req.SourceCallback; ref != nil && ref.Callback == kind {
				visit(actual, req)
				visited = true
			}
			return normal(actual, req)
		})
		_, cmd, err := engine.PrepareNativeParticipantSource(ctx, state, actor, chooser.Sources(src))
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if !visited || cmd == nil || cmd.Type != engine.CommandSetSocialPolicy || len(cmd.Payload) == 0 || cmd.AI == nil || len(cmd.AI.Next.Data) == 0 {
			t.Fatalf("%s: expected visited callback and ordinary slider body with work; visited=%t cmd=%v", kind, visited, cmd)
		}
		if kind == engine.NativeSourceCallbackBeginSliders {
			sources := src
			sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return nil }
			state, _, _, err = engine.ApplyProjectedNativeCommand(ctx, state, *cmd, state.Rules, sources, nil, normal)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestCapturedSliderFactoryInput(t *testing.T) {
	visitCapturedSliders(t, func(actual engine.State, req engine.NativeParticipantProgressRequest) {
		t.Run(string(req.SourceCallback.Callback), func(t *testing.T) { assertSliderFactoryParity(t, actual, req) })
	})
}

func nativeSliderFixture(t testing.TB) engine.State {
	t.Helper()
	// Four-cell governorPublicWorksFixture at BeginSliders with one owned city,
	// a pinned social-policy strategy and a production SliderElement.
	return readCompressedNativeFixture(t, "testdata/native-sliders.json.gz")
}

func readCompressedNativeFixture(t testing.TB, path string) engine.State {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return decodeNativeFixtureState(t, raw)
}

func TestNativeSliderFactoryParity(t *testing.T) {
	state := nativeSliderFixture(t)
	visitSliderCallbacks(t, state, func(actual engine.State, req engine.NativeParticipantProgressRequest) {
		t.Run(string(req.SourceCallback.Callback), func(t *testing.T) { assertSliderFactoryParity(t, actual, req) })
	})
}

func assertSliderFactoryParity(t *testing.T, actual engine.State, req engine.NativeParticipantProgressRequest) {
	t.Helper()
	ctx := context.Background()
	ref, actor := req.SourceCallback, req.Cursor.PlayerID
	full, err := nativeSourceInputFromSnapshot(ctx, actual, req.GameID, actor, ref)
	if err != nil {
		t.Fatal(err)
	}
	narrow, ok := sliderFactoryInput(ctx, actual, req)
	if !ok || len(narrow.Projection.Tiles) != 0 || len(narrow.Projection.Units) != 0 {
		t.Fatal("expected owner-only slider observation", ref.Callback)
	}
	borrowed := &controllerProjectionCallbackContext{Context: ctx}
	if _, ok := sliderFactoryInput(borrowed, actual, req); ok || borrowed.calls != 0 {
		t.Fatal("accepted borrowed context")
	}
	// The full factory must still run every possible mutation/cancellation
	// poll when the context is supplied by a caller.
	borrowedResult, err := projectedNativePolicy(borrowed, actual)(actual, req)
	if err != nil {
		t.Fatal(err)
	}
	old := &controllerProjectionCallbackContext{Context: ctx}
	_ = old.Err() // factory ingress
	oldInput, err := nativeSourceInputFromSnapshot(old, actual, req.GameID, actor, ref)
	if err != nil {
		t.Fatal(err)
	}
	oldResult, err := ai.PlanNativeParticipantFactoryResult(old, oldInput, oldInput.NativeProgram, req)
	if err != nil || old.calls != borrowed.calls || !reflect.DeepEqual(borrowedResult, oldResult) {
		t.Fatalf("borrowed factory differs: old polls=%d new=%d err=%v", old.calls, borrowed.calls, err)
	}
	want, err := ai.PlanNativeParticipantFactoryResult(ctx, full, full.NativeProgram, req)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ai.PlanNativeParticipantFactoryResult(ctx, narrow, narrow.NativeProgram, req)
	if err != nil || !reflect.DeepEqual(want, got) {
		t.Fatal("different slider result including body/work", ref.Callback, err)
	}

	var forms []visibility.ActionProjection
	for _, a := range full.Projection.LegalActions {
		if a.Command == engine.CommandSetSocialPolicy {
			forms = append(forms, a)
		}
	}
	if !reflect.DeepEqual(forms, narrow.Projection.LegalActions) {
		t.Fatal("different ordinary form")
	}
	// A changed but valid slider setting at the same frontier is a fresh read.
	changed := actual
	changed.Nations = append([]engine.Nation(nil), actual.Nations...)
	for i := range changed.Nations {
		if changed.Nations[i].NativeParticipant != nil && changed.Nations[i].NativeParticipant.PlayerID == actor {
			wage := 2
			if *changed.Nations[i].Wages == 2 {
				wage = -2
			}
			changed.Nations[i].Wages = &wage
			break
		}
	}
	next, ok := sliderFactoryInput(ctx, changed, req)
	if !ok || *next.Projection.Diplomacy.Wages == *narrow.Projection.Diplomacy.Wages {
		t.Fatal("reused changed slider observation")
	}
	if narrow.Work != nil && len(narrow.Work.Data) > 0 {
		narrow.Work.Data[0] ^= 1
		if !reflect.DeepEqual(req.OldWork, full.Work) {
			t.Fatal("borrowed work")
		}
		again, ok := sliderFactoryInput(ctx, actual, req)
		if !ok || !reflect.DeepEqual(again.Work, full.Work) {
			t.Fatal("work bytes not detached")
		}
	}
	// Keep the revision and reference fixed: a bad currently visible cell must
	// still produce the original projection error, not yesterday's valid read.
	broken := actual
	broken.Tiles = append([]engine.Tile(nil), actual.Tiles...)
	visible, _ := engine.ObserverTileRows(actual, actor, nil)
	for i := range broken.Tiles {
		if visible[broken.Tiles[i].ID] {
			broken.Tiles[i].Terrain = "missing-slider-terrain"
			break
		}
	}
	if _, ok := sliderFactoryInput(ctx, broken, req); ok {
		t.Fatal("certified malformed visible terrain")
	}
	_, fullErr := nativeSourceInputFromSnapshot(ctx, broken, req.GameID, actor, ref)
	_, gotErr := projectedNativePolicy(ctx, actual)(broken, req)
	if fullErr == nil || gotErr == nil || fullErr.Error() != gotErr.Error() {
		t.Fatalf("error order: full=%v narrow=%v", fullErr, gotErr)
	}
}

func BenchmarkCapturedSliderInput(b *testing.B) {
	visitCapturedSliders(b, func(state engine.State, req engine.NativeParticipantProgressRequest) {
		for _, mode := range []string{"full", "owner"} {
			b.Run(string(req.SourceCallback.Callback)+"/"+mode, func(b *testing.B) {
				b.ReportAllocs()
				ctx := context.Background()
				for range b.N {
					var input ai.ControllerInput
					if mode == "full" {
						var err error
						input, err = nativeSourceInputFromSnapshot(ctx, state, req.GameID, req.Cursor.PlayerID, req.SourceCallback)
						if err != nil {
							b.Fatal(err)
						}
					} else {
						var ok bool
						input, ok = sliderFactoryInput(ctx, state, req)
						if !ok {
							b.Fatal("slider read unavailable")
						}
					}
					if input.SourceCallback == nil || *input.SourceCallback != *req.SourceCallback {
						b.Fatal("wrong measured frontier")
					}
				}
			})
		}
	})
}
