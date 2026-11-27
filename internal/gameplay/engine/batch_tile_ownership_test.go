package engine

import (
	"bytes"
	"reflect"
	"testing"
)

func TestBatchSharesOnePrivateTileAllocationOnlyForEquivalentRepresentations(t *testing.T) {
	for _, id := range []string{"z", "z\xff"} {
		t.Run(id, func(t *testing.T) {
			s := fixtureState()
			s.Tiles = []Tile{{ID: id, Terrain: TerrainPlains}, {ID: "a", Terrain: TerrainPlains}}
			want, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			ref, err := CloneCanonicalState(s)
			if err != nil {
				t.Fatal(err)
			}
			snap, err := PrepareBatchStateSnapshot(s)
			if err != nil {
				t.Fatal(err)
			}
			if shared := &snap.tiles[0] == &snap.state.Tiles[0]; shared != (id == "z") {
				t.Fatalf("storage/read sharing: %v", shared)
			}
			s.Tiles[0].ID = "caller changed"
			one, err := snap.ReadOwned()
			if err != nil {
				t.Fatal(err)
			}
			one.Tiles[0].ID = "reader changed"
			two, err := snap.ReadOwned()
			if err != nil || !reflect.DeepEqual(two.Tiles, ref.Tiles) {
				t.Fatalf("alias/typed tile mismatch: %v", err)
			}
			got, err := snap.CanonicalJSON()
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("storage bytes changed: %v", err)
			}
		})
	}
}
