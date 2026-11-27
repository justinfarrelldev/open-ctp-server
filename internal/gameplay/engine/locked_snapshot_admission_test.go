package engine

import "testing"

func TestOwnedSuccessorCarriesOnlyUnchangedValidationInputs(t *testing.T) {
	state := richState()
	prev, err := PrepareBatchStateSnapshot(state)
	if err != nil {
		t.Fatal(err)
	}
	base, err := prev.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	seq := new(BatchSnapshotSequence)
	w := &participantPublication{base: prev}
	next, err := seq.prepare(base, w)
	if err != nil {
		t.Fatal(err)
	}
	read, err := next.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	if !next.planningFork(read).hasAdmittedInput() {
		t.Fatal("owned successor revalidated unchanged data")
	}
	if !next.publicationAlreadyAdmitted() {
		t.Fatal("replayed the same completed command validation at publication")
	}
	base.Players[0], base.Players[1] = base.Players[1], base.Players[0]
	reordered, err := seq.prepare(base, w)
	if err != nil {
		t.Fatal(err)
	}
	if reordered.validated != nil || reordered.publicationAlreadyAdmitted() {
		t.Fatal("normalization changed player ordering; raw admission escaped")
	}
}

func TestLockedPlannerUsesValidatedPublishedImageOnly(t *testing.T) {
	s, err := PrepareBatchStateSnapshot(richState())
	if err != nil {
		t.Fatal(err)
	}
	_, pub, err := s.PublicationWorld()
	if err != nil || pub == nil {
		t.Fatal(err)
	}
	frontier := pub.Frontier()
	read, err := frontier.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	if !frontier.planningFork(read).hasAdmittedInput() {
		t.Fatal("replayed unchanged published image")
	}
	read.Players[0].ID = ""
	changed := frontier.planningFork(read)
	if changed.hasAdmittedInput() {
		t.Fatal("invalid replacement inherited publication proof")
	}
	_, err = changed.trial()
	_, want := canonicalClone(read)
	if err == nil || want == nil || err.Error() != want.Error() {
		t.Fatal(err, want)
	}
	// Cold decode preserves its own validation/normalization chronology. Merely
	// holding a storage document cannot mint a receipt for its normalized read.
	world, err := s.StorageWorld()
	if err != nil {
		t.Fatal(err)
	}
	cold, err := DecodeBatchStateSnapshot(world.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	read, err = cold.ReadOwned()
	if err != nil || cold.planningFork(read).hasAdmittedInput() {
		t.Fatal("cold input claimed prior local publication", err)
	}
}
