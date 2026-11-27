package engine

import "testing"

func TestLockedPlanningForkTransfersOnlyFixedFields(t *testing.T) {
	s, err := PrepareBatchStateSnapshot(richState())
	if err != nil {
		t.Fatal(err)
	}
	read, err := s.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	// A different raw representation must stay on the ordinary field codec.
	read.Cities[0].Name = "changed\xff"
	wantRoot, err := s.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	wantRoot.Cities[0].Name = read.Cities[0].Name
	wantTrial, err := canonicalClone(read)
	if err != nil {
		t.Fatal(err)
	}
	fork := s.planningFork(read)
	trial, err := fork.trial()
	if err != nil {
		t.Fatal(err)
	}
	if !sameCodecWorld(trial, wantTrial) || !sameCodecWorld(fork.root, wantRoot) {
		t.Fatal("wrong raw or normalized image")
	}
	if &trial.Players[0] != &read.Players[0] {
		t.Fatal("did not transfer independent read")
	}
	trial.Players[0].ID = "discarded"
	trial.Cities[0].Name = "discarded"
	if !sameCodecWorld(fork.root, wantRoot) {
		t.Fatal("planning wrote into apply root")
	}
	after, err := s.ReadOwned()
	if err != nil || after.Players[0].ID == "discarded" || after.Cities[0].Name == "discarded" {
		t.Fatal("planning wrote into snapshot", err)
	}
	read, err = s.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	read.Players[0].ID = ""
	_, wantErr := canonicalClone(read)
	_, err = s.planningFork(read).trial()
	if wantErr == nil || err == nil || err.Error() != wantErr.Error() {
		t.Fatal("raw validation mismatch", err, wantErr)
	}
}

func TestLockedPlanningForkPreservesRawSpareStorage(t *testing.T) {
	s, err := PrepareBatchStateSnapshot(richState())
	if err != nil {
		t.Fatal(err)
	}
	read, err := s.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	n := len(read.Players)
	spare := make([]Player, n+1)
	copy(spare, read.Players)
	spare[n].ID = "raw spare"
	read.Players = spare[:n]
	fork := s.planningFork(read)
	p := fork.root.Players
	if cap(p) != cap(read.Players) || p[:cap(p)][n].ID != "raw spare" {
		t.Fatal("planning transfer replaced raw storage on the apply root")
	}
	trial, err := fork.trial()
	if err != nil {
		t.Fatal(err)
	}
	want, err := canonicalClone(read)
	if err != nil {
		t.Fatal(err)
	}
	if cap(trial.Players) != cap(want.Players) {
		t.Fatal("planning trial retained non-codec storage")
	}
}

// Include the exclusive read, field comparison, raw admission and normalization
// on both paths. Measuring only the avoided codec would hide the journal cost.
func BenchmarkCapturedLockedPlanningFork(b *testing.B) {
	snapshot, err := PrepareBatchStateSnapshot(capturedBatchState(b))
	if err != nil {
		b.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		trial func(State) (State, error)
	}{{"canonical", canonicalClone}, {"journal", func(s State) (State, error) { return snapshot.planningFork(s).trial() }}} {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				s, err := snapshot.ReadOwned()
				if err != nil {
					b.Fatal(err)
				}
				if _, err := test.trial(s); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestLockedPlanningForkValidatesRepairedRead(t *testing.T) {
	state := fixtureState()
	state.Tiles = []Tile{{ID: "tile-\xfe", Terrain: TerrainPlains}, {ID: "tile-\xff", X: 1, Terrain: TerrainPlains}}
	snap, err := PrepareBatchStateSnapshot(state)
	if err != nil {
		t.Fatal(err)
	}
	read, err := snap.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	if read.Tiles[0].ID != read.Tiles[1].ID {
		t.Fatal("fixture did not collapse distinct identities")
	}
	_, wantErr := canonicalClone(read)
	_, err = snap.planningFork(read).trial()
	if err == nil || wantErr == nil || err.Error() != wantErr.Error() {
		t.Fatal("admitted repaired snapshot without raw validation", err, wantErr)
	}
}
