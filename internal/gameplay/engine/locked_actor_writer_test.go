package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestLockedActorWriterSavepoint(t *testing.T) {
	s := phaseTailSession(t)
	s.state.Tiles = []Tile{{ID: "land"}}
	s.sources.actorWriter = new(LockedActorWriter)
	trial, err := s.cloneActorTrial(actorNations)
	if err != nil {
		t.Fatal(err)
	}
	want, err := s.cloneTrial()
	if err != nil || !reflect.DeepEqual(trial.state, want.state) {
		t.Fatal("codec mismatch", err)
	}
	if &trial.state.Tiles[0] != &s.state.Tiles[0] || trial.state.NativeSourceTurn == s.state.NativeSourceTurn || &trial.state.Nations[0] == &s.state.Nations[0] {
		t.Fatal("wrong savepoint ownership")
	}
	trial.state.NativeSourceTurn.Generation++
	trial.state.Nations[0].Gold++
	if reflect.DeepEqual(trial.state.NativeSourceTurn, s.state.NativeSourceTurn) || s.state.Nations[0].Gold != want.state.Nations[0].Gold {
		t.Fatal("rollback wrote through")
	}
	s.state.Tiles[0].ID = "\xff"
	trial, err = s.cloneActorTrial(actorNations)
	if err != nil || trial.state.Tiles[0].ID != "�" || s.state.Tiles[0].ID != "\xff" {
		t.Fatal("noncanonical remainder", err)
	}
	s.state.Tiles[0].ID = "land"
	for _, fn := range []func() (*nativeSourceResolutionSession, error){s.cloneTrial, func() (*nativeSourceResolutionSession, error) {
		s.ctx = struct{ context.Context }{context.Background()}
		return s.cloneActorTrial(actorNations)
	}} {
		trial, err = fn()
		if err != nil || &trial.state.Tiles[0] == &s.state.Tiles[0] {
			t.Fatal("borrowed or unknown handler shared input", err)
		}
	}
}

func TestLockedActorWriterMovePrefixFailure(t *testing.T) {
	s := capturedMoveOrderSession(t)
	h := s.state.NativeSourceTurn
	h.Generation = ^uint64(0) - 1
	h.Events.Current.CallbackFrameGeneration = h.Generation
	s.state.AIObservationTrace = &aiObservationTrace{physicalRecorder: &aiPhysicalBodyRecorder{scope: &aiPhysicalBodyScope{}, referenced: map[string]bool{}, removed: map[string]bool{}}}
	world := *s.state
	cold := *s
	cold.state = &world
	want := cold.runNativeSourceMovePrefix(true)
	tiles := s.state.Tiles
	s.sources.actorWriter = new(LockedActorWriter)
	got := s.runNativeSourceMovePrefix(true)
	if got == nil || want == nil || got.Error() != want.Error() || !reflect.DeepEqual(s.state, cold.state) {
		t.Fatal("partial publication differs", got, want)
	}
	if s.state.NativeSourceTurn.Events.Current != nil || s.state.NativeSourceTurn.Events.Queue[0].Kind != NativeSourceEventMoveArmy || &s.state.Tiles[0] != &tiles[0] {
		t.Fatal("did not retain first publication on a branch savepoint")
	}
}
