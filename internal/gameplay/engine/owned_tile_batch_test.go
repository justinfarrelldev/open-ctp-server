package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

// A new field can introduce a pointer, codec, or JSON omission rule. Review
// the bulk path when these wire shapes change instead of silently sharing it.
func TestOwnedTileBatchFieldInventory(t *testing.T) {
	for typ, n := range map[reflect.Type]int{reflect.TypeFor[Tile](): 13, reflect.TypeFor[NativeCellEnvironment](): 8, reflect.TypeFor[NativeCellCategories](): 7, reflect.TypeFor[NativeCellObjects](): 4, reflect.TypeFor[NativeCellObject](): 2, reflect.TypeFor[Ruin](): 3} {
		if typ.NumField() != n {
			t.Fatalf("review owned tile batch for changed %s schema (%d fields)", typ, typ.NumField())
		}
	}
}

func TestOwnedTileBatchCopiesNativeStorageInBulk(t *testing.T) {
	cost := 2
	p := NativeCellObjects{TileID: "tile", Objects: []NativeCellObject{{ID: "hut"}}}
	env := NativeCellEnvironment{TerrainMoveCost: &cost, Categories: &NativeCellCategories{Version: "v"}}
	ruin := Ruin{Profile: "test"}
	tiles := make([]Tile, 256)
	for i := range tiles {
		tiles[i] = Tile{ID: "tile", NativeCellObjects: &p, NativeEnvironment: &env, Ruin: &ruin}
	}
	raw, e := json.Marshal(tiles)
	if e != nil {
		t.Fatal(e)
	}
	var want []Tile
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	clone := func() []Tile {
		v, e := copyJSONValue(reflect.ValueOf(tiles))
		if e != nil {
			t.Fatal(e)
		}
		return v.Interface().([]Tile)
	}
	got := clone()
	if !reflect.DeepEqual(got, want) {
		t.Fatal("bulk copy differs from codec")
	}
	got[0].NativeCellObjects.Objects[0].ID = "other"
	*got[0].NativeEnvironment.TerrainMoveCost = 4
	got[0].NativeEnvironment.Categories.Version = "changed"
	got[0].Ruin.Profile = "changed"
	if !reflect.DeepEqual(want[1:], got[1:]) || !reflect.DeepEqual(want, tiles) {
		t.Fatal("shared mutable tile storage")
	}
	if n := testing.AllocsPerRun(5, func() { clone() }); n > 16 {
		t.Fatalf("bulk native tile copy allocated %.0f times", n)
	}
}
