package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCapturedEconomicCallbackUsesCurrentAdmission(t *testing.T) {
	for _, kind := range []NativeSourceCallbackKind{NativeSourceCallbackBeginReadiness, NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch} {
		t.Run(string(kind), func(t *testing.T) {
			state := capturedEconomicPolicyState(t, kind)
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
					_, _, e := s.readinessPolicy(nil)
					return e
				}
				_, _, e := s.sliderPolicy(nil)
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

func TestCapturedReadinessAdvanceSharesIngress(t *testing.T) {
	s := capturedEconomicPolicyState(t, NativeSourceCallbackBeginReadiness)
	actor := s.NativeSourceTurn.Actor
	measure := func(advance func(*State, string) error) (float64, *NativeSourceTurnState) {
		var result State
		alloc := testing.AllocsPerRun(2, func() {
			result = s
			if err := advance(&result, actor); err != nil {
				t.Fatal(err)
			}
		})
		return alloc, result.NativeSourceTurn
	}
	old, want := measure(func(s *State, actor string) error {
		if _, err := validateNativeSourceReadiness(*s, actor); err != nil {
			return err
		}
		return enterNativeSourceCallback(s, NativeSourceCallbackBeginSliders)
	})
	got, result := measure(advanceNativeSourceReadiness)
	if got >= old*0.9 || !reflect.DeepEqual(result, want) {
		t.Fatal("readiness transition parity/allocations", got, old)
	}
	t.Logf("transition %.0f allocations vs %.0f", got, old)
}

func capturedEconomicPolicyState(t *testing.T, kind NativeSourceCallbackKind) State {
	t.Helper()
	dir := os.Getenv("CTP_ECONOMIC_FRAME_CAPTURES")
	if dir == "" {
		t.Skip("requires captured economic policy callbacks")
	}
	raw, err := os.ReadFile(filepath.Join(dir, string(kind)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestCapturedEconomicPolicyConsumesOnlyOwnedInput(t *testing.T) {
	for _, kind := range []NativeSourceCallbackKind{NativeSourceCallbackBeginReadiness, NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch} {
		t.Run(string(kind), func(t *testing.T) {
			state := capturedEconomicPolicyState(t, kind)
			r, err := readOnlyRuntimeForState(state)
			if err != nil {
				t.Fatal(err)
			}
			actor := state.NativeSourceTurn.Actor
			want, err := CurrentNativeSourceCallbackReference(state, actor, kind)
			if err != nil {
				t.Fatal(err)
			}
			s := &nativeSourceResolutionSession{state: &state, actor: actor, runtime: r, ctx: context.Background(), processing: true, purpose: nativeParticipantReadPlan, sources: Sources{actorWriter: new(LockedActorWriter)}}
			a := openClosedDispatchAdmission(s.ctx, s)
			a.bindInput(true)
			policy := func() error {
				if kind == NativeSourceCallbackBeginReadiness {
					_, _, err := s.readinessPolicy(a)
					return err
				}
				_, _, err := s.sliderPolicy(a)
				return err
			}
			reached := errors.New("reached factory")
			s.sources.PrepareNativeParticipantProgress = func(_ State, p NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
				if a.admitted != nil || s.dispatchAdmission != nil {
					t.Error("dispatcher input survived into factory")
				}
				if p.SourceCallback == nil || *p.SourceCallback != want {
					t.Errorf("callback differs from cold: %+v", p.SourceCallback)
				}
				return nil, reached
			}
			if got := policy(); got != reached {
				t.Fatal(got)
			}
			// The factory saw the live graph. Its first admission cannot authorize
			// another open after foreign Work changes in place.
			work := state.NativeSourceTurn.Scheduler.Slots[31].Work
			work.Squads = nil
			_, cold := CurrentNativeSourceCallbackReference(state, actor, kind)
			if got := policy(); cold == nil || got == nil || got.Error() != cold.Error() {
				t.Fatalf("after factory: %v; cold: %v", got, cold)
			}
		})
	}
}

func TestCapturedEconomicPolicyRefusesBorrowedPoll(t *testing.T) {
	kind := NativeSourceCallbackBeginSliders
	state := capturedEconomicPolicyState(t, kind)
	r, err := readOnlyRuntimeForState(state)
	if err != nil {
		t.Fatal(err)
	}
	s := &nativeSourceResolutionSession{state: &state, actor: state.NativeSourceTurn.Actor, runtime: r, ctx: context.Background(), processing: true, purpose: nativeParticipantReadPlan, sources: Sources{actorWriter: new(LockedActorWriter)}}
	if _, err := CurrentNativeSourceCallbackReference(state, s.actor, kind); err != nil {
		t.Fatal(err)
	}
	a := openClosedDispatchAdmission(s.ctx, s)
	a.bindInput(true)
	s.ctx = directorPublicationPoll{context.Background(), func() error {
		state.NativeSourceTurn.Scheduler.Slots[31].Work.Squads = nil
		s.ctx = context.Background()
		return nil
	}}
	_, _, got := s.sliderPolicy(a)
	_, cold := CurrentNativeSourceCallbackReference(state, s.actor, kind)
	if cold == nil || got == nil || got.Error() != cold.Error() || a.admitted != nil {
		t.Fatalf("after borrowed poll: %v; cold: %v", got, cold)
	}
}
