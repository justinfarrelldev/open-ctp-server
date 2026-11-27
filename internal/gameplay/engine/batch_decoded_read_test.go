package engine

import (
	"reflect"
	"testing"
)

func TestCapturedParticipantReadOwnsDecodedBranches(t *testing.T) {
	root := capturedBatchState(t)
	var sequence BatchSnapshotSequence
	s, err := sequence.prepare(root, &participantPublication{})
	if err != nil {
		t.Fatal(err)
	}
	if s.validated != &s.state {
		t.Fatal("expected unchanged local validation world")
	}
	sparse := s.decodedFields.codecInput(s.state)
	if sparse.NativeDiplomacy != nil || sparse.NativePhysicalOrder != nil || sparse.NativeMapIntelligence != nil || sparse.NativeDiplomaticGenesis != nil {
		t.Fatal("reopened a prepared decoder branch")
	}
	want, err := copyOwnedStateFields(s.state)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ReadOwned()
	if err != nil || !sameActorStorage(reflect.ValueOf(got), reflect.ValueOf(want)) {
		t.Fatal("storage differs from ordinary read", err)
	}
	got.NativeDiplomacy.Actors[0].PlayerID = "mutated"
	got.NativePhysicalOrder.Actors[0].UnitIDs[0] = "mutated"
	got.NativeMapIntelligence.Recipients[0].Grants["mutated"] = NativeMapUnitGrant{}
	got.NativeDiplomaticGenesis.Entries[0].Participants[0] = "mutated"
	again, err := s.ReadOwned()
	if err != nil || !sameActorStorage(reflect.ValueOf(again), reflect.ValueOf(want)) {
		t.Fatal("read escaped into snapshot", err)
	}
}

// Neither arbitrary locked bytes nor a successful validation of a publication
// say that the local producer copied this particular branch.
func TestBatchDecodedReadColdCodecFailure(t *testing.T) {
	state := State{NativePhysicalOrder: &NativePhysicalOrderState{Version: "absent required rosters"}}
	_, want := copyOwnedStateFields(state)
	if want == nil {
		t.Fatal("expected invalid roster codec")
	}
	snap := &BatchStateSnapshot{state: state, locked: []byte(`{}`)}
	for _, receipt := range []*State{nil, &state, &snap.state} {
		snap.validated = receipt
		if got := snap.decodedFields.codecInput(snap.state); got.NativePhysicalOrder != state.NativePhysicalOrder {
			t.Fatal("dropped cold decoder")
		}
		if _, err := snap.ReadOwned(); err == nil || err.Error() != want.Error() {
			t.Fatal("error differs from cold codec", err, want)
		}
	}
}

func TestBatchDecodedReadRequiresUnchangedParticipantInput(t *testing.T) {
	var seq BatchSnapshotSequence
	root := richState()
	root.AchievedFeatIDs = []string{} // omitted by the field codec
	s, err := seq.prepare(root, &participantPublication{})
	if err != nil {
		t.Fatal(err)
	}
	if s.state.AchievedFeatIDs != nil || len(s.decodedFields) != 0 {
		t.Fatal("non-fixed participant input supplied a read image")
	}
	root.AchievedFeatIDs = nil
	cold, err := seq.Prepare(root)
	if err != nil || len(cold.decodedFields) != 0 {
		t.Fatal("ordinary publication supplied a participant read image", err)
	}
}
