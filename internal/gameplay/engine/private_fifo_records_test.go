package engine

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestPrivateFIFORecordsDiscardCitySightAtLateRefusal(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	s.sources.actorWriter = new(LockedActorWriter)
	city := &s.state.Cities[0]
	city.OwnerID, city.TypeID = "robot", s.runtime.Units[0].ID
	city.NativeEconomy = &NativeCityEconomyState{Vision: &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: 2, Radar: 2}}
	appendNativeOwnedCity(s.state, city.OwnerID, city.ID)
	h := s.state.NativeSourceTurn.Events
	h.Queue[0].Kind, h.Queue[0].SubjectID = NativeSourceEventCityVision, city.ID
	h.Queue[1].Kind, h.Queue[1].SubjectID = NativeSourceEventUnitVision, "missing-foreign-unit"
	// Use a codec-fixed city as the predecessor: on a read-only declaration
	// the writer may lend this very record, not a normalized replacement.
	fixed, err := copyOwnedStateFields(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	*s.state = fixed
	prior := s.state.Cities[0].NativeEconomy.Vision
	if err := s.runUnitVisionEvents(); err == nil {
		t.Fatal("accepted missing third vision subject")
	}
	if s.state.NativeSourceTurn.Events.Consumed != 0 || prior.Radar != 2 || s.state.Units[0].NativeVision.Radar != 2 {
		t.Fatal("failed third callback leaked earlier city/unit sight")
	}
}

func TestPrivateFIFORecordsClearPhaseProof(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	s.sources.actorWriter = new(LockedActorWriter)
	fork := phasePolicyFork{fixed: true, publishedCopy: true}
	if err := s.runPrivateFIFOWith(privatePhaseTails, callbackNeedsAdmission, &fork); err != nil {
		t.Fatal(err)
	}
	if fork.fixed || fork.publishedCopy {
		t.Fatalf("record savepoint renewed phase proof: %+v", fork)
	}
}

func TestPrivateFIFORecordSavepoints(t *testing.T) {
	for _, body := range []privateFIFOBody{privateVision, privatePhaseTails} {
		for _, mode := range []string{"accepted", "late refusal", "borrowed", "escaped"} {
			if mode == "late refusal" && body != privateVision {
				continue
			}
			run := func(locked bool) (State, error) {
				var s *nativeSourceResolutionSession
				if body == privateVision {
					s = nativeSourceVisionQueue(t)
				} else {
					s = phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
				}
				if mode == "late refusal" {
					s.state.NativeSourceTurn.Events.Queue[0].SubjectID = "missing"
				}
				if mode == "borrowed" {
					s.ctx = struct{ context.Context }{context.Background()}
				}
				w := new(LockedActorWriter)
				if locked {
					s.sources.actorWriter = w
				}
				w.tiles.escaped = mode == "escaped"
				prior := s.state.NativeSourceTurn
				units := s.state.Units
				err := s.runPrivateFIFO(body, callbackNeedsAdmission)
				if err != nil && mode != "late refusal" || err == nil && mode == "late refusal" {
					t.Fatalf("%d %s unexpected error: %v", body, mode, err)
				}
				if prior.Events.Consumed != 0 || body == privateVision && units[0].NativeVision.Radar != 2 {
					t.Fatalf("%d %s modified predecessor", body, mode)
				}
				if locked && (w.slotImages[0] != nil) != (mode == "accepted" || mode == "late refusal") {
					t.Fatalf("%d %s: wrong scheduler savepoint route", body, mode)
				}
				return *s.state, err
			}
			want, e1 := run(false)
			got, e2 := run(true)
			if !reflect.DeepEqual(want, got) || e1 != nil && e1.Error() != e2.Error() {
				t.Fatalf("%d %s: cold/owned outcomes differ (%v; %v)", body, mode, e1, e2)
			}
		}
	}
}
