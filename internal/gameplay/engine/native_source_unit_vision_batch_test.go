package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceVisionQueue(t *testing.T) *nativeSourceResolutionSession {
	t.Helper()
	s := queuedSourceVisionSession(t, nil)
	if err := beginNativeSourceEvent(s.state, s); err != nil {
		t.Fatal(err)
	}
	return s
}

func queuedSourceVisionSession(t *testing.T, configure func(*rules.RuntimeRules)) *nativeSourceResolutionSession {
	t.Helper()
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) {
		if configure != nil {
			configure(r)
		}
		r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion
		r.Units[0].OriginalClass = &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion}
	})
	h := state.NativeSourceTurn
	h.Stage, h.Generation, h.Actor = NativeSourceStageDispatch, 3, "normal"
	h.Events.SelectedActor = "normal"
	round := int32(1)
	nationForID(&state, "nation-normal").NativeParticipant.SourceRound = &round
	state.Phase.ActivePlayerIndex = 0
	h.Events.Queue = nil
	for i, id := range []string{"foreign-1", "foreign-2"} {
		state.Units = append(state.Units, Unit{ID: id, OwnerID: "robot", TypeID: r.Units[0].ID, TileID: "tile"})
		if err := NativePhysicalUnitAppended(&state, id); err != nil {
			t.Fatal(err)
		}
		h.Events.Queue = append(h.Events.Queue, NativeSourceEvent{Serial: uint64(i + 1), Turn: 1, PlayerRound: 1, Actor: "normal", SubjectID: id, Kind: NativeSourceEventUnitVision})
	}
	for i := range state.Units {
		state.Units[i].NativeVision = &NativeUnitVision{Version: nativeUnitVisionVersion, Radar: 2}
	}
	h.Events.Queue = append(h.Events.Queue, NativeSourceEvent{Serial: 3, Turn: 1, PlayerRound: 1, Actor: "normal", Kind: NativeSourceEventBeginAgreements})
	h.Events.NextSerial = 4
	return &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: "normal", processing: true}
}
func TestOwnedVisionRunConsumesOnlyContiguousVision(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	original := s.state.Units
	if err := s.runUnitVisionEvents(); err != nil {
		t.Fatal(err)
	}
	p := s.state.NativeSourceTurn.Events
	if p.Current != nil || p.Consumed != 2 || len(p.Queue) != 1 || p.Queue[0].Kind != NativeSourceEventBeginAgreements {
		t.Fatalf("unexpected frontier: %+v", p)
	}
	for i, u := range s.state.Units {
		if u.NativeVision.Radar != 0 || original[i].NativeVision.Radar != 2 {
			t.Fatal("vision missing or leaked")
		}
	}
}
func TestOwnedVisionRunRollsBackInvalidSecondSubject(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	s.state.NativeSourceTurn.Events.Queue[0].SubjectID = "missing"
	if err := s.runUnitVisionEvents(); err == nil || s.state.NativeSourceTurn.Events.Consumed != 0 || s.state.Units[0].NativeVision.Radar != 2 {
		t.Fatal("invalid second subject did not roll back private run", err)
	}
}

func TestOwnedVisionRunRejectsBorrowedMutation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*nativeSourceResolutionSession)
	}{
		{"world", func(s *nativeSourceResolutionSession) { s.state.Tiles[0].Pollution++ }},
		{"same revision scheduler", func(s *nativeSourceResolutionSession) { s.state.NativeSourceTurn.Scheduler.NextGoalSequence = 0 }},
		{"trace", func(s *nativeSourceResolutionSession) {
			s.state.AIObservationTrace = &aiObservationTrace{cities: []AICityObservation{{CityID: "changed"}}}
		}},
		{"runtime", func(s *nativeSourceResolutionSession) {
			s.runtime.Units[0].OriginalClass.VisionStandard = !s.runtime.Units[0].OriginalClass.VisionStandard
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := nativeSourceVisionQueue(t)
			s.ctx = &controllerRuleMutationContext{Context: context.Background(), mutate: func() { tc.mutate(s) }}
			if err := s.runUnitVisionEvents(); !errors.Is(err, ErrNativeSourceFrameUnavailable) || s.state.NativeSourceTurn.Events.Consumed != 0 || s.state.Units[0].NativeVision.Radar != 2 {
				t.Fatal("published across changed borrowed input", err)
			}
		})
	}
}
func TestOwnedVisionRunCancellation(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	s.ctx = &nativeCancelAfterChecks{Context: context.Background(), limit: 4}
	if err := s.runUnitVisionEvents(); !errors.Is(err, context.Canceled) || s.state.NativeSourceTurn.Events.Consumed != 0 || s.state.Units[0].NativeVision.Radar != 2 {
		t.Fatal("published cancelled vision run", err)
	}
}

// The comparison side reproduces the old one-trial-per-event loop. In
// particular, compare the transient trace and FIFO generations too, not just
// the vision bits. Eligibility still comes from ordinary event entry.
func TestOwnedVisionRunMatchesSeparateWorldTrials(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	city := &s.state.Cities[0]
	city.OwnerID = "robot"
	city.TypeID = s.runtime.Units[0].ID
	city.NativeEconomy = &NativeCityEconomyState{Vision: &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: 2, Radar: 2}}
	appendNativeOwnedCity(s.state, "robot", city.ID)
	s.state.AIObservationTrace = &aiObservationTrace{cities: []AICityObservation{{CityID: city.ID}}}
	q := s.state.NativeSourceTurn.Events.Queue
	q[0].Kind, q[0].SubjectID = NativeSourceEventCityVision, city.ID
	reference := *s
	state := *s.state
	reference.state = &state
	for i := 0; i < 2; i++ {
		if i != 0 {
			if err := beginNativeSourceEvent(reference.state, &reference); err != nil {
				t.Fatal(err)
			}
		}
		trial, unchanged, err := reference.ownedCallbackTrial()
		if err != nil {
			t.Fatal(err)
		}
		if err = trial.applyCurrentVisionEvent(); err != nil {
			t.Fatal(err)
		}
		if err = unchanged(); err != nil {
			t.Fatal(err)
		}
		*reference.state = *trial.state
	}
	if err := s.runUnitVisionEvents(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*reference.state, *s.state) {
		t.Fatal("batched vision differs from separate owned callbacks")
	}
}

// Keep the former one-owned-world, full-validation-per-step implementation
// as the oracle: unlike a per-event deep clone it measures frontier work alone.
func fullVisionBatch(s *nativeSourceResolutionSession) error {
	t, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	for {
		if err := t.applyCurrentVisionEvent(); err != nil {
			return err
		}
		q := t.state.NativeSourceTurn.Events.Queue
		if len(q) == 0 || q[0].Kind != NativeSourceEventUnitVision {
			break
		}
		if err := t.check(); err != nil {
			return err
		}
		if !t.canContinueCallbackRun() {
			break
		}
		if err := beginNativeSourceEvent(t.state, t); err != nil {
			return err
		}
		if err := t.renewOwnedSourceTurn(); err != nil {
			return err
		}
	}
	if err := check(); err != nil {
		return err
	}
	*s.state = *t.state
	return nil
}
func TestPrivateVisionFrontierWork(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	p := s.state.NativeSourceTurn.Events
	e := p.Queue[0]
	p.Queue = nil
	for i := 0; i < 16; i++ {
		e.Serial = uint64(2 + i)
		p.Queue = append(p.Queue, e)
	}
	p.NextSerial = 18
	before := *s.state
	var want State
	run := func(f func(*nativeSourceResolutionSession) error) float64 {
		return testing.AllocsPerRun(2, func() {
			*s.state = before
			if err := f(s); err != nil {
				t.Fatal(err)
			}
		})
	}
	full := run(fullVisionBatch)
	want = *s.state
	private := run((*nativeSourceResolutionSession).runUnitVisionEvents)
	if !reflect.DeepEqual(want, *s.state) {
		t.Fatal("private frontier changed resulting trace")
	}
	t.Logf("allocations: full %.0f private %.0f", full, private)
	if private >= full*.8 {
		t.Fatal("private run repeatedly validates or clones read-only history")
	}
}

func (trial *nativeSourceResolutionSession) applyCurrentVisionEvent() error {
	if _, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackUnitVision); err != nil {
		return err
	}
	if err := trial.writeCurrentVision(nil); err != nil {
		return err
	}
	return trial.finishCurrentSourceEvent()
}

func TestPrivateVisionRejectsLateGenerationExhaustion(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	h := s.state.NativeSourceTurn
	h.Generation = ^uint64(0) - 2
	h.Events.Current.CallbackFrameGeneration = h.Generation
	if err := s.runUnitVisionEvents(); err == nil || s.state.NativeSourceTurn != h || h.Events.Consumed != 0 || s.state.Units[0].NativeVision.Radar != 2 {
		t.Fatal("second completion published past generation bound", err)
	}
}

func TestPrivateVisionRejectsUnrelatedMalformedHistory(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	h := s.state.NativeSourceTurn
	h.Director.GameActions.Count++ // no queued matching army execution
	if err := s.runUnitVisionEvents(); err == nil || s.state.NativeSourceTurn != h || h.Events.Consumed != 0 || s.state.Units[0].NativeVision.Radar != 2 {
		t.Fatal("private run admitted malformed director history", err)
	}
}
