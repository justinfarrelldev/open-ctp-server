package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCapturedEconomicCallbackUsesCurrentAdmission(t *testing.T) {
	dir := os.Getenv("CTP_ECONOMIC_FRAME_CAPTURES")
	if dir == "" {
		t.Skip("requires captured economic policy callbacks")
	}
	for _, kind := range []NativeSourceCallbackKind{NativeSourceCallbackBeginReadiness, NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch} {
		t.Run(string(kind), func(t *testing.T) {
			raw, e := os.ReadFile(filepath.Join(dir, string(kind)+".json"))
			if e != nil {
				t.Fatal(e)
			}
			var state State
			if e = json.Unmarshal(raw, &state); e != nil {
				t.Fatal(e)
			}
			r, e := runtimeRulesForState(state)
			if e != nil {
				t.Fatal(e)
			}
			actor := state.NativeSourceTurn.Events.SelectedActor
			ref, e := CurrentNativeSourceCallbackReference(state, actor, kind)
			if e != nil {
				t.Fatal(e)
			}
			stop := errors.New("factory reached")
			s := nativeSourceResolutionSession{state: &state, actor: actor, runtime: r, ctx: context.Background(), purpose: nativeParticipantReadPlan, sources: Sources{PrepareNativeParticipantProgress: func(_ State, p NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
				if p.SourceCallback == nil || *p.SourceCallback != ref {
					t.Fatal("factory reference changed")
				}
				return nil, stop
			}}}
			policy := func() error {
				if kind == NativeSourceCallbackBeginReadiness {
					_, _, e := s.readinessPolicy()
					return e
				}
				_, _, e := s.sliderPolicy()
				return e
			}
			old := func() {
				if kind == NativeSourceCallbackBeginReadiness {
					_, e = validateNativeSourceReadiness(state, actor)
				} else {
					_, e = validateNativeSourceSliders(state, actor, kind)
				}
				if e != nil {
					t.Fatal(e)
				}
				_, e = requestNativeSourcePolicy(state, actor, nil, r, s.sources, s.purpose)
				if e != stop {
					t.Fatal(e)
				}
			}
			original := testing.AllocsPerRun(3, old)
			got := testing.AllocsPerRun(3, func() {
				if e := policy(); e != stop {
					t.Fatal(e)
				}
			})
			t.Logf("policy %.0f vs two admissions %.0f allocations", got, original)
			if got > original*0.85 {
				t.Fatal("duplicate callback admission")
			}
			state.NativeSourceTurn.Events.Current.CallbackOrdinal++
			if err := policy(); err == nil || err == stop {
				t.Fatal("invalid callback reached factory")
			}
		})
	}
}
