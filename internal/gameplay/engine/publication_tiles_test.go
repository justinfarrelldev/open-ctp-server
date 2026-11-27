package engine

import (
	"bytes"
	"testing"
)

func TestEqualPublicationTileChecksOwnedNestedValues(t *testing.T) {
	tile := func() Tile {
		cost := 3
		return Tile{ID: "t", NativeEnvironment: &NativeCellEnvironment{TerrainMoveCost: &cost, Categories: &NativeCellCategories{}}, NativeCellObjects: &NativeCellObjects{Objects: []NativeCellObject{}}, Ruin: &Ruin{ValueRoll: 9}}
	}
	a, b := tile(), tile()
	if !sameGuardTile(a, b) {
		t.Fatal("detached values differ")
	}
	for _, change := range []func(*Tile){
		func(v *Tile) { v.Pollution++ },
		func(v *Tile) { v.NativeCellObjects.Objects = nil },
		func(v *Tile) { v.NativeCellObjects.Version = "new" },
		func(v *Tile) { v.NativeEnvironment.Categories.Installation = true },
		func(v *Tile) { *v.NativeEnvironment.TerrainMoveCost++ },
		func(v *Tile) { v.NativeEnvironment.TileID = "new" },
		func(v *Tile) { v.Ruin.ValueRoll++ },
	} {
		b = tile()
		change(&b)
		if sameGuardTile(a, b) {
			t.Fatal("accepted changed tile", b)
		}
	}
}

func TestPublicationWorldFromUsesOnlyPrivateStorageTiles(t *testing.T) {
	s := fixtureState()
	s.Tiles = []Tile{{ID: "b", X: 1, Terrain: TerrainPlains}, {ID: "a", Terrain: TerrainPlains}}
	first, e := PrepareBatchStateSnapshot(s)
	if e != nil {
		t.Fatal(e)
	}
	world, typed, e := first.PublicationWorld()
	if e != nil || typed == nil {
		t.Fatal("no published predecessor", e)
	}
	base := typed.Frontier()
	read, e := base.ReadOwned()
	if e != nil {
		t.Fatal(e)
	}
	// If ReadOwned leaked a tile, the comparator would see two 17s and
	// incorrectly copy the published (zero-pollution) row.
	read.Tiles[0].Pollution = 17
	s = read
	next, e := PrepareBatchStateSnapshot(s)
	if e != nil {
		t.Fatal(e)
	}
	want, e := CanonicalStateJSON(s)
	if e != nil {
		t.Fatal(e)
	}
	s.Tiles[0].Pollution = 9
	cold, e := DecodeBatchStateSnapshot(world.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	for _, prior := range []*BatchStateSnapshot{nil, first, cold, base} {
		got, _, e := next.PublicationWorldFrom(prior)
		if e != nil || !bytes.Equal(got.Bytes(), want) {
			t.Fatal("wrong publication", e)
		}
	}
}
