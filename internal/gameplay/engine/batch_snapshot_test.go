package engine

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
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

func TestPublishedBatchSnapshotUsesStorageNormalization(t *testing.T) {
	s := richState()
	s.Deadlines = []Deadline{}
	s.Overlays = []TileOverlay{}
	population := 8
	s.Fog[0].CityPopulation = &population
	local, err := CloneCanonicalState(s)
	if err != nil {
		t.Fatal(err)
	}
	p, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	population++
	s.Units[0].Effects[0].ID = "mutated"
	got, err := p.ReadOwned()
	if err != nil || !reflect.DeepEqual(local, got) {
		t.Fatal("transaction-local clone changed", err)
	}
	world, published, err := p.PublicationWorld()
	if err != nil || published == nil {
		t.Fatal("expected typed publication", err)
	}
	cold, err := DecodeCanonicalStateJSON(world.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if cold.Deadlines != nil || cold.Overlays != nil || local.Deadlines == nil || local.Overlays == nil {
		t.Fatal("fixture must exercise different storage and local normalization")
	}
	got, err = published.Frontier().ReadOwned()
	if err != nil || !reflect.DeepEqual(got, cold) {
		t.Fatal("publication differs from exact cold decode", err)
	}
}

func TestPublishedBatchSnapshotRequiresDecodableDocumentDepth(t *testing.T) {
	s := fixtureState()
	// A legacy document that's independently valid in the pin exceeds the
	// decoder's maximum nesting depth only inside the enclosing stored state.
	d := append([]byte(`{"x":`), bytes.Repeat([]byte{'['}, 9998)...)
	d = append(d, '0')
	d = append(d, bytes.Repeat([]byte{']'}, 9998)...)
	d = append(d, '}')
	s.Rules.Definitions = d
	s.Rules.ContentHash = hashBytes(d)
	frontier, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	w, typed, err := frontier.PublicationWorld()
	if w == nil || err != nil {
		t.Fatal(err)
	}
	if _, e := DecodeCanonicalStateJSON(w.Bytes()); e == nil {
		t.Fatal("cold decoder accepted excessive nesting")
	}
	if typed != nil {
		t.Fatal("typed read bypassed cold document nesting limit")
	}
}

func TestPublishedBatchSnapshotRejectsNormalizedArmyMembership(t *testing.T) {
	s := fixtureState()
	s.Tiles = []Tile{{ID: "T", Terrain: TerrainPlains}}
	s.Armies = []Army{{ID: "G", OwnerID: "player-a", UnitIDs: []string{"z", "a"}}}
	// The first empty tile leaves the legacy membership check unset. In
	// storage order, the tiled unit comes first and that same check fails.
	s.Units = []Unit{
		{ID: "z", OwnerID: "player-a", ArmyID: "G"},
		{ID: "a", OwnerID: "player-a", ArmyID: "G", TileID: "T"},
	}
	want, err := CloneCanonicalState(s)
	if err != nil {
		t.Fatal(err)
	}
	p, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.ReadOwned()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("transaction-local clone changed", err)
	}
	world, published, err := p.PublicationWorld()
	if err != nil || world == nil {
		t.Fatal("expected storable world", err)
	}
	if _, err := DecodeCanonicalStateJSON(world.Bytes()); err == nil || err.Error() != "army membership is invalid" {
		t.Fatalf("expected cold rejection after sorting army members, got %v", err)
	}
	if published != nil {
		t.Fatal("typed publication admitted cold-rejected army membership")
	}
}

func BenchmarkCapturedBatchPublicationProduction(b *testing.B) {
	s := capturedBatchState(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := PrepareBatchStateSnapshot(s)
		if err != nil {
			b.Fatal(err)
		}
		if _, h, err := p.PublicationWorld(); err != nil || h == nil {
			b.Fatal(err)
		}
	}
}

func TestPublishedBatchSnapshotOwnsBothRepresentations(t *testing.T) {
	s := richState()
	s.Cities[0].Name = "replacement: �"
	prepared, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	cold, err := DecodeBatchStateSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	want, err := cold.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	encoded, h, err := prepared.PublicationWorld()
	if err != nil {
		t.Fatal(err)
	}
	s.Cities[0].Name = "caller mutation"
	*prepared = BatchStateSnapshot{}
	*encoded = stateparts.World{}
	for i := 0; i < 2; i++ {
		snap := h.Frontier()
		got, err := snap.ReadOwned()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("read differs from cold: %v", err)
		}
		got.Cities[0].Name = "consumer mutation"
		body, err := snap.CanonicalJSON()
		if err != nil || !bytes.Equal(body, raw) {
			t.Fatal("wrong published bytes", err)
		}
		body[0] = 0
		exposed, err := snap.StorageWorld()
		if err != nil {
			t.Fatal(err)
		}
		*exposed = stateparts.World{}
		*snap = BatchStateSnapshot{}
	}
}

func TestCapturedPublishedBatchSnapshot(t *testing.T) {
	s := capturedBatchState(t)
	p, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	world, h, err := p.PublicationWorld()
	if err != nil {
		t.Fatal(err)
	}
	raw := world.Bytes()
	cold, err := DecodeBatchStateSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := cold.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	s.Tiles[0].ID = "caller mutation"
	if env := s.Tiles[0].NativeEnvironment; env != nil {
		env.TileID = "factory mutation"
	}
	for i := 0; i < 2; i++ {
		f := h.Frontier()
		got, err := f.ReadOwned()
		if err != nil || !reflect.DeepEqual(got, expected) {
			t.Fatal("published graph differs from locked decode", err)
		}
		got.Tiles[0].ID = "reader mutation"
		if env := got.Tiles[0].NativeEnvironment; env != nil {
			env.TileID = "reader mutation"
		}
		b, err := f.CanonicalJSON()
		if err != nil || !bytes.Equal(b, raw) {
			t.Fatal("different publication world", err)
		}
	}
}

func TestPublicationDoesNotAdmitLossyIdentities(t *testing.T) {
	s := fixtureState()
	s.Deadlines = []Deadline{{ID: "bad\xff", Phase: "turn", AtUnix: 1}, {ID: "bad\xfe", Phase: "turn", AtUnix: 2}}
	p, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	world, h, err := p.PublicationWorld()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeBatchStateSnapshot(world.Bytes()); err == nil {
		t.Fatal("cold decoder failed to reject repaired duplicate IDs")
	}
	if h != nil {
		t.Fatal("typed publication admitted a world rejected by a cold load")
	}
}

func BenchmarkCapturedPublishedBatchRead(b *testing.B) {
	p, err := PrepareBatchStateSnapshot(capturedBatchState(b))
	if err != nil {
		b.Fatal(err)
	}
	world, h, err := p.PublicationWorld()
	if err != nil || h == nil {
		b.Fatal("no publication", err)
	}
	raw := world.Bytes()
	for _, hot := range []bool{false, true} {
		name := "cold"
		if hot {
			name = "published"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var snap *BatchStateSnapshot
				if hot {
					snap = h.Frontier()
				} else {
					var err error
					snap, err = DecodeBatchStateSnapshot(raw)
					if err != nil {
						b.Fatal(err)
					}
				}
				if _, err := snap.ReadOwned(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestPublishedReadMatchesOrdinaryHumanDecode(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state func(testing.TB) State
	}{{"fixture", func(testing.TB) State { return richState() }}, {"rev97", capturedBatchState}} {
		t.Run(tc.name, func(t *testing.T) {
			state := tc.state(t)
			p, err := PrepareBatchStateSnapshot(state)
			if err != nil {
				t.Fatal(err)
			}
			world, typed, err := p.PublicationWorld()
			if err != nil {
				t.Fatal(err)
			}
			got, err := typed.Frontier().ReadOwned()
			if err != nil {
				t.Fatal(err)
			}
			want, err := DecodeCanonicalStateJSON(world.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < reflect.TypeFor[State]().NumField(); i++ {
				if !reflect.DeepEqual(reflect.ValueOf(got).Field(i).Interface(), reflect.ValueOf(want).Field(i).Interface()) {
					t.Errorf("published human read differs at %s", reflect.TypeFor[State]().Field(i).Name)
				}
			}
		})
	}
}

func TestColdReadCannotMintTypedPublication(t *testing.T) {
	raw, err := CanonicalStateJSON(richState())
	if err != nil {
		t.Fatal(err)
	}
	cold, err := DecodeBatchStateSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	world, typed, err := cold.PublicationWorld()
	if err != nil || typed != nil || !bytes.Equal(world.Bytes(), raw) {
		t.Fatal("only the final successor encoder may mint a typed publication", err)
	}
}
