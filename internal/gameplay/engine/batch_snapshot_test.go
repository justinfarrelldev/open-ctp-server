package engine

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"
)

func TestBatchStateSnapshotOwnership(t *testing.T) {
	s := richState()
	population := 5
	s.Fog[0].CityPopulation = &population
	s.Cities[0].Name = "invalid\xff"
	assertBatchSnapshot(t, s, func() { population = 8; s.Cities[0].Name = "changed" })
}

func TestBatchStateSnapshotNestedTiles(t *testing.T) {
	s := fixtureState()
	s.Tiles = []Tile{{ID: "tile-a", Terrain: TerrainPlains}}
	s.Rules.Definitions = []byte(`{"tiles":null}`)
	s.Rules.ContentHash = hashBytes(s.Rules.Definitions)
	assertBatchSnapshot(t, s, func() { s.Rules.Definitions[0] = 0; s.Tiles[0].ID = "changed" })
}

func TestBatchStateSnapshotDeniedFrontiers(t *testing.T) {
	failure := errors.New("physical callback failed")
	s := fixtureState()
	s.NativePhysicalOrderError = failure
	if snap, err := PrepareBatchStateSnapshot(s); snap != nil || !errors.Is(err, failure) {
		t.Fatal("captured a denied physical frontier", err)
	}
	for _, snap := range []*BatchStateSnapshot{nil, {}} {
		if _, err := snap.ReadOwned(); err == nil {
			t.Fatal("read an unadmitted snapshot")
		}
		if _, err := snap.CanonicalJSON(); err == nil {
			t.Fatal("encoded an unadmitted snapshot")
		}
	}
}

func TestDecodeBatchStateSnapshotOwnsLockedBytes(t *testing.T) {
	raw, err := CanonicalStateJSON(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	raw = append([]byte("  "), raw...)
	want := bytes.Clone(raw)
	snap, err := DecodeBatchStateSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] = 0
	for i := 0; i < 2; i++ {
		got, err := snap.CanonicalJSON()
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("locked storage bytes changed", err)
		}
		got[0] = 0
	}
	if bad, err := DecodeBatchStateSnapshot(raw); err == nil || bad != nil {
		t.Fatal("invalid locked bytes admitted")
	}
}

func capturedBatchState(t testing.TB) State {
	t.Helper()
	path := os.Getenv("CTP_VALIDATION_CAPTURE")
	if path == "" {
		t.Skip("set CTP_VALIDATION_CAPTURE to canonical state JSON")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCapturedBatchStateSnapshot(t *testing.T) {
	s := capturedBatchState(t)
	assertBatchSnapshot(t, s, func() {
		if len(s.Tiles) > 0 {
			s.Tiles[0].ID = "mutated"
			if env := s.Tiles[0].NativeEnvironment; env != nil {
				env.TileID = "mutated"
			}
		}
	})
}

func assertBatchSnapshot(t *testing.T, s State, mutate func()) {
	t.Helper()
	want, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	owned, err := CloneCanonicalState(s)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	mutate()
	for i := 0; i < 2; i++ {
		got, err := snap.ReadOwned()
		if err != nil || !reflect.DeepEqual(owned, got) {
			t.Fatalf("owned read %d differs: %v", i, err)
		}
		got.Players[0].ID = "mutated"
		body, err := snap.CanonicalJSON()
		if err != nil || !bytes.Equal(body, want) {
			t.Fatalf("canonical bytes differ: %v", err)
		}
		body[0] = 0
	}
}

func BenchmarkCapturedBatchFrontierRead(b *testing.B) {
	s := capturedBatchState(b)
	snap, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"validate-copy", "snapshot"} {
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if mode == "snapshot" {
					_, err = snap.ReadOwned()
				} else {
					_, err = CloneCanonicalState(s)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
