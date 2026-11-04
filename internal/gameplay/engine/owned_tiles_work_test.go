package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestOwnedTileCopyMatchesJSONCodecAndDoesNotBorrowNativePointers(t *testing.T) {
	zero := 0
	tiles := []Tile{{ID: "<tile>\u2028", Terrain: TerrainPlains, GoodID: "bad-utf8-\xff", NativeEnvironment: &NativeCellEnvironment{Version: "v", TerrainMoveCost: &zero, TileID: "<tile>\u2028"}}, {ID: "ordinary", Terrain: TerrainOcean}}
	raw, err := json.Marshal(tiles)
	if err != nil {
		t.Fatal(err)
	}
	var want []Tile
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	copied, err := copyJSONValue(reflect.ValueOf(tiles))
	if err != nil {
		t.Fatal(err)
	}
	got := copied.Interface().([]Tile)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("typed tile clone differs from actual JSON semantics", got, want)
	}
	*got[0].NativeEnvironment.TerrainMoveCost = 42
	got[0].NativeEnvironment.TileID = "changed"
	if *tiles[0].NativeEnvironment.TerrainMoveCost != 0 || tiles[0].NativeEnvironment.TileID != "<tile>\u2028" {
		t.Fatal("typed tile clone borrowed native graph")
	}
}
func TestOwnedTileSliceCopyDoesNotReparseValidatedWholeMap(t *testing.T) {
	tiles := make([]Tile, 256)
	for i := range tiles {
		tiles[i] = Tile{ID: "tile", Terrain: TerrainPlains, Open: true}
	}
	allocations := testing.AllocsPerRun(3, func() {
		if _, err := copyJSONValue(reflect.ValueOf(tiles)); err != nil {
			panic(err)
		}
	})
	if allocations > float64(len(tiles)*10) {
		t.Fatalf("validated tile slice still reparsed through JSON: %.0f allocations for %d tiles", allocations, len(tiles))
	}
}
