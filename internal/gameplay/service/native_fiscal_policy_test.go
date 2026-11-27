package service

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func visitCapturedFiscalCallbacks(t testing.TB, visit func(engine.State, engine.NativeParticipantProgressRequest)) {
	t.Helper()
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		t.Skip("requires rev97 established-ai capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if state.Revision != 97 {
		t.Skip("requires rev97 established-ai capture")
	}
	ctx := context.Background()
	normal := projectedNativePolicy(ctx, state)
	actor := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex]
	calls := 0
	chooser := engine.ProjectedNativePolicy(func(actual engine.State, request engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
		ref := request.SourceCallback
		if ref != nil && (ref.Callback == engine.NativeSourceCallbackPublicWorks || ref.Callback == engine.NativeSourceCallbackScience) {
			calls++
			visit(actual, request)
		}
		return normal(actual, request)
	})
	_, _, err = engine.PrepareNativeParticipantSource(ctx, state, actor, chooser.Sources(engine.Sources{}))
	if err != nil || calls != 2 {
		t.Fatalf("rev97 fiscal callbacks=%d: %v", calls, err)
	}
}

func TestCapturedFiscalCallbackObservation(t *testing.T) {
	visitCapturedFiscalCallbacks(t, func(state engine.State, req engine.NativeParticipantProgressRequest) {
		actor := req.Cursor.PlayerID
		ctx := context.Background()
		normal := projectedNativePolicy(ctx, state)
		for _, p := range state.Players {
			if p.Controller != engine.ControllerAI {
				continue
			}
			full, err := controllerInputFromSnapshot(ctx, state, state.AIControl.GameID, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			narrow, ok := visibility.ReadOwnFiscalPolicy(state, p.ID)
			if !ok {
				t.Fatal("fiscal observation unavailable", p.ID)
			}
			if !reflect.DeepEqual(narrow.Rates, full.Projection.Diplomacy.FiscalRates) || !reflect.DeepEqual(narrow.Cursor, full.Projection.OwnNativeParticipant) || !reflect.DeepEqual(narrow.Reference, full.SourceCallback) || !reflect.DeepEqual(narrow.Identity, full.Projection.OwnNativeIdentity) || !reflect.DeepEqual(narrow.DiplomaticParticipant, full.Projection.OwnNativeDiplomaticParticipant) {
				t.Fatal("different observation for", p.ID)
			}
			if p.ID != actor {
				continue
			}
			if len(full.Projection.Tiles) >= len(state.Tiles) {
				t.Fatal("fixture must omit unseen tiles")
			}
			if !settledNativeFiscalPolicy(ctx, state, full.Work, req) {
				t.Fatal("actual settled rate not recognized")
			}
			got, err := normal(state, req)
			if err != nil {
				t.Fatal(err)
			}
			want, err := ai.PlanNativeParticipantFactoryResult(ctx, full, full.NativeProgram, req)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("different factory disposition/body/work", err)
			}
			assertFiscalFallbackParity(t, state, req)
			changed := req
			changed.Cursor.Invocation++
			if settledNativeFiscalPolicy(ctx, state, full.Work, changed) {
				t.Fatal("changed cursor accepted")
			}
			// The full chooser may need ordinary legal advice or report malformed rates.
			// Neither a different rate nor an invalid quote can certify bodyless work.
			for _, v := range []int{-1, 1, 101} {
				quote := *narrow.Rates
				if req.SourceCallback.Callback == engine.NativeSourceCallbackScience {
					quote.SciencePercent = &v
				} else {
					quote.PublicWorksPercent = &v
				}
				narrow.Rates = &quote
				if ai.SettledNativeFiscalPolicy(narrow, full.Identity(), full.Version, full.Work, req) {
					t.Fatal("altered quote certified", v)
				}
			}
		}
	})
}

func assertFiscalFallbackParity(t *testing.T, state engine.State, req engine.NativeParticipantProgressRequest) {
	t.Helper()
	ctx := context.Background()
	actor := req.Cursor.PlayerID
	// A borrowed context can change state at any poll. The production
	// factory must retain the old projector and chooser's exact polls.
	borrowed := &controllerProjectionCallbackContext{Context: ctx}
	if settledNativeFiscalPolicy(borrowed, state, req.OldWork, req) || borrowed.calls != 0 {
		t.Fatal("borrowed context probed")
	}
	got, err := projectedNativePolicy(borrowed, state)(state, req)
	if err != nil {
		t.Fatal(err)
	}
	old := &controllerProjectionCallbackContext{Context: ctx}
	if err := old.Err(); err != nil {
		t.Fatal(err)
	} // gateway poll before the identity/work guards
	before, err := nativeSourceInputFromSnapshot(old, state, req.GameID, actor, req.SourceCallback)
	if err != nil {
		t.Fatal(err)
	}
	want, err := ai.PlanNativeParticipantFactoryResult(old, before, before.NativeProgram, req)
	if err != nil || !reflect.DeepEqual(got, want) || old.calls != borrowed.calls {
		t.Fatalf("borrowed factory differs: full=%d selected=%d: %v", old.calls, borrowed.calls, err)
	}
	broken := state
	broken.Tiles = append([]engine.Tile(nil), state.Tiles...)
	visible, _ := engine.ObserverTileRows(state, actor, nil)
	for i := range broken.Tiles {
		if visible[broken.Tiles[i].ID] {
			broken.Tiles[i].Terrain = "invalid-current-movement-terrain"
			break
		}
	}
	if settledNativeFiscalPolicy(ctx, broken, req.OldWork, req) {
		t.Fatal("invalid current terrain certified")
	}
	_, fullErr := nativeSourceInputFromSnapshot(ctx, broken, req.GameID, actor, req.SourceCallback)
	_, gotErr := projectedNativePolicy(ctx, state)(broken, req)
	if fullErr == nil || gotErr == nil || fullErr.Error() != gotErr.Error() {
		t.Fatalf("invalid current terrain errors: full=%v selected=%v", fullErr, gotErr)
	}
}

func BenchmarkCapturedFiscalPolicy(b *testing.B) {
	visitCapturedFiscalCallbacks(b, func(state engine.State, req engine.NativeParticipantProgressRequest) {
		for _, mode := range []string{"full", "settled"} {
			b.Run(string(req.SourceCallback.Callback)+"/"+mode, func(b *testing.B) {
				b.ReportAllocs()
				ctx := context.Background()
				for j := 0; j < b.N; j++ {
					if mode == "full" {
						in, err := nativeSourceInputFromSnapshot(ctx, state, req.GameID, req.Cursor.PlayerID, req.SourceCallback)
						if err != nil {
							b.Fatal(err)
						}
						if _, err = ai.PlanNativeParticipantFactoryResult(ctx, in, in.NativeProgram, req); err != nil {
							b.Fatal(err)
						}
					} else {
						if !settledNativeFiscalPolicy(ctx, state, req.OldWork, req) {
							b.Fatal("missing settled result")
						}
						if _, err := engine.NewNativePolicyDecision(req, engine.NativeParticipantPolicyKnownNone, nil); err != nil {
							b.Fatal(err)
						}
					}
				}
			})
		}
	})
}

// The one-cell fixture uses the engine tests’ synthetic lifecycle catalog and
// cell-object rules. A female CIV birth retains STRATEGY_DIPLOMATIC_DEFAULT
// (science 60); B_TYRANNY caps the ordinary applied rate at 50. The fixture
// is positioned at science within its first Begin, not a completed turn replay.
// Change the nation's actual current rate before the engine seals the request,
// not the detached projection after policy selection.
func TestNativeFiscalFactoryParity(t *testing.T) {
	raw, err := os.ReadFile("testdata/native-fiscal-science.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		rate    int
		settled bool
	}{{"settled", 50, true}, {"changed", 20, false}} {
		t.Run(tc.name, func(t *testing.T) {
			state, err := engine.DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			state.Nations[0].SciencePercent = &tc.rate
			actor := state.Players[0].ID
			ctx := context.Background()
			called := false
			done := errors.New("fiscal result compared")
			chooser := engine.ProjectedNativePolicy(func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
				if req.SourceCallback == nil || req.SourceCallback.Callback != engine.NativeSourceCallbackScience {
					t.Fatalf("unexpected callback %v", req.SourceCallback)
				}
				called = true
				full, err := nativeSourceInputFromSnapshot(ctx, actual, req.GameID, actor, req.SourceCallback)
				if err != nil {
					t.Fatal(err)
				}
				view, ok := visibility.ReadOwnFiscalPolicy(actual, actor)
				if !ok || !reflect.DeepEqual(view.Rates, full.Projection.Diplomacy.FiscalRates) {
					t.Fatal("narrow/full fiscal projection differs")
				}
				assertFiscalFallbackParity(t, actual, req)
				if settledNativeFiscalPolicy(ctx, actual, full.Work, req) != tc.settled {
					t.Fatal("incorrect shortcut eligibility")
				}
				want, err := ai.PlanNativeParticipantFactoryResult(ctx, full, full.NativeProgram, req)
				if err != nil {
					t.Fatal(err)
				}
				got, err := projectedNativePolicy(ctx, state)(actual, req)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatal("factory disposition/body/work differ", err)
				}
				if tc.settled {
					none, err := engine.NewNativePolicyDecision(req, engine.NativeParticipantPolicyKnownNone, nil)
					if err != nil || !reflect.DeepEqual(got, none) {
						t.Fatal("expected known-none", err)
					}
					return nil, done
				}
				return got, nil
			})
			_, cmd, err := engine.PrepareNativeParticipantSource(ctx, state, actor, chooser.Sources(engine.Sources{}))
			if !called {
				t.Fatalf("missing science callback: %v", err)
			}
			if tc.settled {
				if !errors.Is(err, done) {
					t.Fatal(err)
				}
				return
			}
			if err != nil || cmd == nil || cmd.Type != engine.CommandSetScienceRate || string(cmd.Payload) != `{"science_percent":60}` || cmd.AI == nil {
				t.Fatal("expected ordinary science proposal and work", cmd, err)
			}
		})
	}
}
