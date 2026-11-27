package engine

import (
	"context"
	"math"
	"reflect"
	"testing"
)

func TestPhasePolicyTrialOwnsOnlyWriterBranches(t *testing.T) {
	s := phaseTailSession(t)
	full, err := s.cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	full.state.Tiles = []Tile{{ID: "owned"}}
	want, err := full.cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	got, err := full.cloneTrialWith(&phasePolicyFork{fixed: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.state, want.state) {
		t.Fatal("trial differs from full codec")
	}
	if &got.state.Tiles[0] != &full.state.Tiles[0] {
		t.Fatal("copied unrelated private world")
	}
	if got.state.NativeSourceTurn == full.state.NativeSourceTurn || &got.state.Nations[0] == &full.state.Nations[0] || got.state.AIObservationTrace == full.state.AIObservationTrace {
		t.Fatal("shared writer roots")
	}
}

func TestPhasePolicyForkRequiresStableRemainder(t *testing.T) {
	s := phaseTailSession(t)
	s.state.Generation = &GenerationMetadata{GeneratorVersion: "\xff"}
	var fork phasePolicyFork
	first, err := fork.copyFields(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	if fork.fixed || first.Generation.GeneratorVersion != "�" {
		t.Fatal("accepted noncanonical remainder")
	}
	second, err := fork.copyFields(first)
	if err != nil {
		t.Fatal(err)
	}
	if !fork.fixed || second.Generation == first.Generation {
		t.Fatal("failed to certify detached stable remainder")
	}
	third, err := fork.copyFields(second)
	if err != nil || third.Generation != second.Generation {
		t.Fatal("lost certified private branch", err)
	}
}

// Each FinishBegin has an older head, so it must return to the dispatcher.
// Exhaust completion of the second event AFTER entry has committed.
func TestPhasePolicyDispatcherKeepsEnteredFailure(t *testing.T) {
	run := func(ctx context.Context) (State, error) {
		s := phaseTailSession(t)
		s.ctx = ctx
		h := s.state.NativeSourceTurn
		h.Generation = math.MaxUint64 - 2
		h.Events.Current.CallbackFrameGeneration = h.Generation
		h.Events.Queue = append(h.Events.Queue, NativeSourceEvent{Kind: NativeSourceEventFinishBegin, Actor: s.actor, Serial: h.Events.NextSerial, Turn: 1, PlayerRound: 1})
		h.Events.NextSerial++
		original := s.state.NativeSourceTurn
		s.processing = false
		_, err := s.runInline()
		if original.Events.Current == nil || original.Events.Consumed != 0 {
			t.Fatal("wrote through borrowed ingress")
		}
		return *s.state, err
	}
	want, werr := run(struct{ context.Context }{context.Background()})
	got, gerr := run(context.Background())
	if werr == nil || gerr == nil || gerr.Error() != werr.Error() || !reflect.DeepEqual(got, want) {
		t.Fatal("different failed frontier", gerr, werr)
	}
	p := got.NativeSourceTurn.Events
	if p.Consumed != 1 || p.Current == nil || p.Current.Serial != 2 {
		t.Fatal("did not retain exactly the first completion and second entry", p, gerr)
	}
}

func TestPhasePolicyMotivationTrialCapturedRollback(t *testing.T) {
	s := motivationRunCapture(t)
	s, err := s.cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	s.state.NativeSourceTurn.Generation = math.MaxUint64 - 21
	s.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = s.state.NativeSourceTurn.Generation
	cold := *s
	root := *s.state
	cold.state = &root
	want := cold.runMotivationsWithStrategy(true, callbackNeedsAdmission)
	got := s.runMotivationTrial(true, callbackNeedsAdmission, &phasePolicyFork{fixed: true})
	if want == nil || got == nil || want.Error() != got.Error() || !reflect.DeepEqual(*s.state, *cold.state) {
		t.Fatal("different late strategy failure", got, want)
	}
}
