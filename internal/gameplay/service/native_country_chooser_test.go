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

func visitCountryChoosers(t testing.TB, state engine.State, visit func(engine.State, engine.NativeParticipantProgressRequest)) {
	t.Helper()
	ctx := context.Background()
	actor := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex]
	normal := projectedNativePolicy(ctx, state)
	var kinds []engine.NativeSourceCallbackKind
	chooser := engine.ProjectedNativePolicy(func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
		if ref := req.SourceCallback; ref != nil && (ref.Callback == engine.NativeSourceCallbackGovernment || ref.Callback == engine.NativeSourceCallbackResearch) {
			kinds = append(kinds, ref.Callback)
			visit(actual, req)
		}
		return normal(actual, req)
	})
	_, _, err := engine.PrepareNativeParticipantSource(ctx, state, actor, chooser.Sources(engine.Sources{}))
	if err != nil || !reflect.DeepEqual(kinds, []engine.NativeSourceCallbackKind{engine.NativeSourceCallbackGovernment, engine.NativeSourceCallbackResearch}) {
		t.Fatalf("entered %v: %v", kinds, err)
	}
}

func countryPG97(t testing.TB) engine.State {
	t.Helper()
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		t.Skip("requires PG97 capture")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	s := decodeNativeFixtureState(t, raw)
	if s.Revision != 97 {
		t.Fatal("expected PG97")
	}
	return s
}

func TestCapturedCountryChoosers(t *testing.T) {
	visitCountryChoosers(t, countryPG97(t), func(s engine.State, req engine.NativeParticipantProgressRequest) {
		t.Run(string(req.SourceCallback.Callback), func(t *testing.T) {
			got := assertCountryChooser(t, s, req)
			none, err := engine.NewNativePolicyDecision(req, engine.NativeParticipantPolicyKnownNone, nil)
			if err != nil || !reflect.DeepEqual(got, none) {
				t.Fatal("unchanged PG97 choice did not yield known-none", err)
			}
			assertCountryFallback(t, s, req)
		})
	})
}

func assertCountryChooser(t *testing.T, s engine.State, req engine.NativeParticipantProgressRequest) *engine.NativePolicyFactoryResult {
	t.Helper()
	ctx := context.Background()
	full, err := nativeSourceInputFromSnapshot(ctx, s, req.GameID, req.Cursor.PlayerID, req.SourceCallback)
	if err != nil {
		t.Fatal(err)
	}
	in, ok := countryChooserFactoryInput(ctx, s, req)
	if !ok || len(in.Projection.Tiles)+len(in.Projection.Units) != 0 {
		t.Fatal("expected decision-specific projection")
	}
	if !reflect.DeepEqual(in.Work, full.Work) || in.CatalogHash != full.CatalogHash || in.RulesHash != full.RulesHash {
		t.Fatal("changed owner work or rule pins")
	}
	cmd := engine.CommandSetGovernment
	if req.SourceCallback.Callback == engine.NativeSourceCallbackResearch {
		cmd = engine.CommandSetResearch
		if len(in.Projection.Rules.Advances) != len(full.Projection.Rules.Advances) || in.Projection.Rules.ResearchStopsVersion != full.Projection.Rules.ResearchStopsVersion || in.Projection.Rules.PlayerIndexVersion != full.Projection.Rules.PlayerIndexVersion || !reflect.DeepEqual(in.Projection.Diplomacy.OwnResearchStops, full.Projection.Diplomacy.OwnResearchStops) || !reflect.DeepEqual(in.Projection.Players, full.Projection.Players) || !reflect.DeepEqual(in.Projection.Research.NativeOffers, full.Projection.Research.NativeOffers) {
			t.Fatal("changed research mask, history or player order")
		}
		for _, a := range in.Projection.Rules.Advances {
			if a.Cost != 0 {
				t.Fatal("display advance costs retained")
			}
		}
		for i, a := range full.Projection.Rules.Advances {
			if in.Projection.Rules.Advances[i].ID != a.ID || in.Projection.Rules.Advances[i].SourceIndex != a.SourceIndex {
				t.Fatal("source advance ordinal lost")
			}
		}
	}
	var forms []visibility.ActionProjection
	for _, a := range full.Projection.LegalActions {
		if a.Command == cmd {
			forms = append(forms, a)
		}
	}
	if !reflect.DeepEqual(forms, in.Projection.LegalActions) {
		t.Fatal("ordinary forms differ", forms, in.Projection.LegalActions)
	}
	want, e := ai.PlanNativeParticipantFactoryResult(ctx, full, full.NativeProgram, req)
	if e != nil {
		t.Fatal(e)
	}
	if in.Work != nil && len(in.Work.Data) > 0 {
		in.Work.Data[0] ^= 1
		if reflect.DeepEqual(in.Work, req.OldWork) || !reflect.DeepEqual(full.Work, req.OldWork) {
			t.Fatal("narrow work borrows original CAS root")
		}
		in.Work.Data[0] ^= 1
	}
	got, e := ai.PlanNativeParticipantFactoryResult(ctx, in, in.NativeProgram, req)
	if e != nil || !reflect.DeepEqual(want, got) {
		t.Fatal("different policy body/disposition/work", e)
	}
	if _, ok := countryChooserFactoryInput(struct{ context.Context }{ctx}, s, req); ok {
		t.Fatal("borrowed context narrowed")
	}
	ref := *req.SourceCallback
	ref.FrameGeneration++
	req.SourceCallback = &ref
	if _, ok := countryChooserFactoryInput(ctx, s, req); ok {
		t.Fatal("stale reference narrowed")
	}
	return got
}

func assertCountryFallback(t *testing.T, s engine.State, req engine.NativeParticipantProgressRequest) {
	t.Helper()
	ctx := context.Background()
	actor := req.Cursor.PlayerID
	borrowed := &controllerProjectionCallbackContext{Context: ctx}
	got, err := projectedNativePolicy(borrowed, s)(s, req)
	if err != nil {
		t.Fatal(err)
	}
	before := &controllerProjectionCallbackContext{Context: ctx}
	if err := before.Err(); err != nil {
		t.Fatal(err)
	}
	full, err := nativeSourceInputFromSnapshot(before, s, req.GameID, actor, req.SourceCallback)
	if err != nil {
		t.Fatal(err)
	}
	want, err := ai.PlanNativeParticipantFactoryResult(before, full, full.NativeProgram, req)
	if err != nil || !reflect.DeepEqual(got, want) || borrowed.calls != before.calls {
		t.Fatalf("borrowed fallback full=%d actual=%d: %v", before.calls, borrowed.calls, err)
	}
	broken := s
	broken.Tiles = append([]engine.Tile(nil), s.Tiles...)
	visible, _ := engine.ObserverTileRows(s, actor, nil)
	for i := range broken.Tiles {
		if visible[broken.Tiles[i].ID] {
			broken.Tiles[i].Terrain = "invalid-country-terrain"
			break
		}
	}
	if _, ok := countryChooserFactoryInput(ctx, broken, req); ok {
		t.Fatal("changed visible geometry narrowed")
	}
	_, fullErr := nativeSourceInputFromSnapshot(ctx, broken, req.GameID, actor, req.SourceCallback)
	_, selectedErr := projectedNativePolicy(ctx, s)(broken, req)
	if fullErr == nil || selectedErr == nil || fullErr.Error() != selectedErr.Error() {
		t.Fatalf("full=%v selected=%v", fullErr, selectedErr)
	}
	badRules := s
	badRules.Rules.Definitions = []byte(`{"invalid-country-rules":true}`)
	if _, ok := countryChooserFactoryInput(ctx, badRules, req); ok {
		t.Fatal("different rule bytes narrowed at same hash")
	}
	_, fullErr = nativeSourceInputFromSnapshot(ctx, badRules, req.GameID, actor, req.SourceCallback)
	_, selectedErr = projectedNativePolicy(ctx, s)(badRules, req)
	if fullErr == nil || selectedErr == nil || fullErr.Error() != selectedErr.Error() {
		t.Fatalf("rule errors: full=%v selected=%v", fullErr, selectedErr)
	}
	changed := s
	changed.Rules.ContentHash = "other"
	if _, err := projectedNativePolicy(ctx, s)(changed, req); err == nil {
		t.Fatal("different rule pin accepted")
	}
	req.OldWork = &engine.AIPlayerWork{PlayerID: "changed"}
	if _, err := projectedNativePolicy(ctx, s)(s, req); err == nil {
		t.Fatal("changed work accepted")
	}
}

// Start a new sealed planner request after changing the actor's current choice.
// The unchanged PG97 opener proceeds through both settled callbacks instead.
func TestCapturedCountryOrdinaryBodies(t *testing.T) {
	for _, kind := range []engine.NativeSourceCallbackKind{engine.NativeSourceCallbackGovernment, engine.NativeSourceCallbackResearch} {
		t.Run(string(kind), func(t *testing.T) {
			s := countryPG97(t)
			actor := s.Phase.ActivePlayerOrder[s.Phase.ActivePlayerIndex]
			cmdType := engine.CommandSetGovernment
			var body string
			for i := range s.Nations {
				n := &s.Nations[i]
				if n.NativeParticipant == nil || n.NativeParticipant.PlayerID != actor {
					continue
				}
				if kind == engine.NativeSourceCallbackGovernment {
					body = `{"government_id":"` + n.GovernmentID + `"}`
					n.GovernmentID = "GOVERNMENT_ANARCHY"
				} else {
					cmdType = engine.CommandSetResearch
					body = `{"advance_id":"` + n.ResearchTargetID + `"}`
					n.ResearchTargetID = ""
				}
			}
			ctx := context.Background()
			normal := projectedNativePolicy(ctx, s)
			called := false
			policy := engine.ProjectedNativePolicy(func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
				if ref := req.SourceCallback; ref != nil && ref.Callback == kind {
					called = true
					assertCountryChooser(t, actual, req)
				}
				return normal(actual, req)
			})
			_, cmd, err := engine.PrepareNativeParticipantSource(ctx, s, actor, policy.Sources(engine.Sources{}))
			if err != nil || !called || cmd == nil || cmd.Type != cmdType || string(cmd.Payload) != body || cmd.AI == nil {
				t.Fatalf("expected %s %s with work; got %v (%v)", cmdType, body, cmd, err)
			}
		})
	}
}

func TestCountryChooserInputs(t *testing.T) {
	raw, err := os.ReadFile("testdata/native-fiscal-science.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []engine.NativeSourceCallbackKind{engine.NativeSourceCallbackGovernment, engine.NativeSourceCallbackResearch} {
		t.Run(string(kind), func(t *testing.T) {
			s := decodeNativeFixtureState(t, raw)
			h := s.NativeSourceTurn.Events.Current
			h.Callback = kind
			phase := engine.NativeParticipantPhaseResearch
			ordinal := 4
			if kind == engine.NativeSourceCallbackGovernment {
				ordinal = 1
				phase = engine.NativeParticipantPhaseGovernment
			}
			h.CallbackOrdinal = ordinal
			h.CallbackFrameGeneration = uint64(ordinal + 1)
			s.NativeSourceTurn.Generation = h.CallbackFrameGeneration
			s.Nations[0].NativeParticipant.Phase = phase
			stop := errors.New("checked country input")
			policy := engine.ProjectedNativePolicy(func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
				if req.SourceCallback.Callback != kind {
					t.Fatal("wrong callback")
				}
				assertCountryChooser(t, actual, req)
				assertCountryFallback(t, actual, req)
				return nil, stop
			})
			_, _, err := engine.PrepareNativeParticipantSource(context.Background(), s, s.Players[0].ID, policy.Sources(engine.Sources{}))
			if !errors.Is(err, stop) {
				t.Fatal(err)
			}
		})
	}
}

func BenchmarkCapturedCountryChoosers(b *testing.B) {
	visitCountryChoosers(b, countryPG97(b), func(s engine.State, req engine.NativeParticipantProgressRequest) {
		for _, mode := range []string{"full", "country"} {
			b.Run(string(req.SourceCallback.Callback)+"/"+mode, func(b *testing.B) {
				b.ReportAllocs()
				ctx := context.Background()
				for i := 0; i < b.N; i++ {
					var in ai.ControllerInput
					var err error
					if mode == "full" {
						in, err = nativeSourceInputFromSnapshot(ctx, s, req.GameID, req.Cursor.PlayerID, req.SourceCallback)
						if err != nil {
							b.Fatal(err)
						}
					} else {
						var ok bool
						in, ok = countryChooserFactoryInput(ctx, s, req)
						if !ok {
							b.Fatal("unexpected fallback")
						}
					}
					if _, err := ai.PlanNativeParticipantFactoryResult(ctx, in, in.NativeProgram, req); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	})
}
