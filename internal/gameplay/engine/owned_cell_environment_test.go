package engine

import (
	"reflect"
	"strconv"
	"testing"
)

func TestOwnedCellEnvironmentCopy(t *testing.T) {
	cost := 7
	env := &NativeCellEnvironment{Version: "version", TileID: "tile\xff", Categories: &NativeCellCategories{Version: "source", RoadLevel: 1}, TerrainMoveCost: &cost}
	for _, src := range []*NativeCellEnvironment{nil, {}, env} {
		value := reflect.ValueOf(src)
		want, err := jsonCodecCopy(value)
		if err != nil {
			t.Fatal(err)
		}
		got, err := copyJSONValue(value)
		if err != nil || !reflect.DeepEqual(got.Interface(), want.Interface()) {
			t.Fatal("copy differs from JSON codec", err)
		}
		if src == env {
			owned := got.Interface().(*NativeCellEnvironment)
			*owned.TerrainMoveCost = 42
			owned.Categories.RoadLevel = 2
			if cost != 7 || env.Categories.RoadLevel != 1 {
				t.Fatal("borrowed mutable native environment")
			}
		}
	}
	alloc := testing.AllocsPerRun(10, func() {
		_, err := copyJSONValue(reflect.ValueOf(env))
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("owned cell environment allocations: %.0f", alloc)
	if alloc > 20 {
		t.Fatalf("per-cell ownership requires %.0f allocations; want <=20", alloc)
	}
}

func BenchmarkOwnedCellEnvironment9800(b *testing.B) {
	tiles := make([]Tile, 9800)
	for i := range tiles {
		tile := &tiles[i]
		tile.ID = strconv.Itoa(i)
		cost := 100
		tile.NativeEnvironment = &NativeCellEnvironment{Version: NativeCellEnvironmentVersion, TileID: tile.ID, TerrainID: "TERRAIN_PLAINS", TerrainMoveCost: &cost, Categories: &NativeCellCategories{Version: "categories"}}
	}
	value := reflect.ValueOf(tiles)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := copyJSONValue(value); err != nil {
			b.Fatal(err)
		}
	}
}
