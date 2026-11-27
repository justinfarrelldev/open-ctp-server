package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestMatchingPrefixSlotAdmission(t *testing.T) {
	s := unrankedMatchingFixture(t)
	b := newMatchingPrefixAdmission(s)
	if b == nil {
		t.Fatal("missing private scope")
	}
	check := func(b *matchingPrefixAdmission) {
		if err := b.scheduler(*s.state, s.runtime); err != nil {
			t.Fatal(err)
		}
	}
	check(b)
	cold := testing.AllocsPerRun(4, func() { check(nil) })
	hot := testing.AllocsPerRun(4, func() { check(b) })
	if hot >= cold*.8 {
		t.Fatalf("selected-slot repeat %.0f allocations vs %.0f cold", hot, cold)
	}
	w := s.state.NativeSourceTurn.Scheduler.Slots[1].Work
	w.TotalAgents++
	want := validateNativeSourceSchedulerState(*s.state, s.runtime)
	got := b.scheduler(*s.state, s.runtime)
	if want == nil || got == nil || got.Error() != want.Error() {
		t.Fatalf("selected work: %v vs cold %v", got, want)
	}
}

// An enclosing ordinary movement can have an active observation recorder.
// Classification and matching neither use its scope nor write its fact. A
// borrowed poll must still make the entire loop cold, even on that path.
func TestMatchingPrefixInsideObservedBody(t *testing.T) {
	s := unrankedMatchingFixture(t)
	s.state.AIObservationTrace = &aiObservationTrace{physicalRecorder: &aiPhysicalBodyRecorder{}}
	if newMatchingPrefixAdmission(s) == nil {
		t.Fatal("read-only recorder blocked private matching")
	}
	s.ctx = context.WithValue(context.Background(), struct{}{}, true)
	if newMatchingPrefixAdmission(s) != nil {
		t.Fatal("borrowed poll retained private admission")
	}
}

func TestMatchingPrefixRenewedIdleImages(t *testing.T) {
	s := unrankedMatchingFixture(t)
	b := newMatchingPrefixAdmission(s)
	h := s.state.NativeSourceTurn
	fresh, err := copyOwnedSourceTurnFields(h)
	if err != nil {
		t.Fatal(err)
	}
	// Alternate already-normalized registries as the private writer and codec
	// do. Different allocations do not by themselves invalidate historical rows.
	run := func(b *matchingPrefixAdmission) {
		for _, turn := range []*NativeSourceTurnState{h, fresh} {
			s.state.NativeSourceTurn = turn
			if err := b.scheduler(*s.state, s.runtime); err != nil {
				t.Fatal(err)
			}
		}
	}
	run(b)
	cold := testing.AllocsPerRun(4, func() { run(nil) })
	hot := testing.AllocsPerRun(4, func() { run(b) })
	if hot >= cold*.9 {
		t.Fatalf("stable idle images %.0f allocations vs cold %.0f", hot, cold)
	}
	next := cloneNativeSourceTurn(fresh)
	next.Scheduler.Slots[31].Goals = nil
	s.state.NativeSourceTurn = next
	want := validateNativeSourceSchedulerState(*s.state, s.runtime)
	got := b.scheduler(*s.state, s.runtime)
	if want == nil || got == nil || got.Error() != want.Error() {
		t.Fatalf("foreign writer normalization: %v vs cold %v", got, want)
	}
}

func TestMatchingPrefixDependencies(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*NativeSourceTurnState)
	}{
		{"foreign FIFO head", func(h *NativeSourceTurnState) {
			h.Events.Queue = append(h.Events.Queue, NativeSourceEvent{Kind: NativeSourceEventProcessMatches, Actor: "other"})
		}},
		{"clock regression", func(h *NativeSourceTurnState) { h.Generation-- }},
		{"serial regression", func(h *NativeSourceTurnState) { h.Events.NextSerial-- }},
		{"other actor", func(h *NativeSourceTurnState) { h.Actor = "other" }},
		{"selected origins", func(h *NativeSourceTurnState) { h.Scheduler.Slots[1].NewGoals = []NativeSourceGoal{{Sequence: 1}} }},
		{"foreign matching work head", func(h *NativeSourceTurnState) {
			h.Scheduler.Slots[31].Work.Matching = &NativeSourceMatchingPass{Batch: &NativeSourceMoveBatch{WorkBase: &NativeSourceBatchWork{}}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := unrankedMatchingFixture(t)
			b := newMatchingPrefixAdmission(s)
			if err := b.scheduler(*s.state, s.runtime); err != nil {
				t.Fatal(err)
			}
			h := s.state.NativeSourceTurn
			// Tripwire: ordinary foreign work can be skipped only while still in the
			// private write set. A cold fallback (or an affected FIFO slot) must read it.
			h.Scheduler.Slots[31].Work.PrunedCounts["unexpected"] = 1
			tc.change(h)
			want := validateNativeSourceSchedulerState(*s.state, s.runtime)
			got := b.scheduler(*s.state, s.runtime)
			if want == nil || got == nil || got.Error() != want.Error() {
				t.Fatalf("scoped %v vs cold %v", got, want)
			}
		})
	}
}

func TestMatchingPrefixAdmitsParticipantInputsOnlyInOwnedRun(t *testing.T) {
	s := unrankedMatchingFixture(t)
	b := newMatchingPrefixAdmission(s)
	check := func(b *matchingPrefixAdmission) error { return b.participantInputs(*s.state, s.actor, s.runtime) }
	if err := check(b); err != nil {
		t.Fatal(err)
	}
	// Read tripwire, not admissible ingress: a matching handler has no player
	// controller writer. A borrowed step or a different FIFO context stays cold.
	for i := range s.state.Players {
		if s.state.Players[i].ID == s.actor {
			s.state.Players[i].Controller = "unreadable"
		}
	}
	if err := check(b); err != nil {
		t.Fatal("stable participant inputs read again", err)
	}
	if err := check(nil); err == nil {
		t.Fatal("cold ingress accepted controller")
	}
	s.state.NativeSourceTurn.Events.Current.Kind = NativeSourceEventBeginTurn
	if err := check(b); err == nil {
		t.Fatal("participant admission escaped matching run")
	}
	s.state.NativeSourceTurn.Events.Current.Kind = NativeSourceEventProcessMatches
	if err := check(b); err == nil {
		t.Fatal("participant admission revived across a foreign callback")
	}
}

// Cold paths for the separate-trial differential tests.
func nativeSourceUnrankedMatchInputs(state State, actor string, runtime *rules.RuntimeRules) error {
	return matchingInputsWithAdmission(state, actor, runtime, nil)
}

func (s *nativeSourceResolutionSession) runUnrankedSquadChangesInTrial() error {
	return s.processMatchingSquads(nil)
}

func (s *nativeSourceResolutionSession) admitMatchCallback(kind NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	return s.matchCallbackWithAdmission(kind, nil)
}
