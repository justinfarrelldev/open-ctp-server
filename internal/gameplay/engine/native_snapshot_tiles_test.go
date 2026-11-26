package engine

import (
	"bytes"
	"encoding"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
)

func TestGuardedWorldMatchesWireSnapshot(t *testing.T) {
	cost := 3
	before := State{Tiles: []Tile{{ID: "\xff", NativeEnvironment: &NativeCellEnvironment{TerrainMoveCost: &cost, Categories: &NativeCellCategories{RoadLevel: 2}}, NativeCellObjects: &NativeCellObjects{Objects: []NativeCellObject{}}, Ruin: &Ruin{ValueRoll: 8}}}}
	base, e := nativeWorldRuntimeSnapshot(before, nil)
	if e != nil {
		t.Fatal(e)
	}
	v, e := captureGuardedWorld(before, nil)
	if e != nil {
		t.Fatal(e)
	}
	check := func() {
		raw, e := nativeWorldRuntimeSnapshot(before, nil)
		same, err := v.matches(before, nil)
		if err != e || same != bytes.Equal(raw, base) {
			t.Fatal("wire mismatch", same, e, err)
		}
	}
	check()
	before.Tiles[0].ID = "\xfe"
	check()
	cost++
	check()
	cost--
	before.Tiles[0].NativeCellObjects.Objects = nil
	check()
	before.Tiles[0].NativeCellObjects.Objects = []NativeCellObject{}
	before.Tiles[0].NativeEnvironment.Categories.RoadLevel++
	check()
	before.Tiles = nil
	check()
	for _, ts := range [][]Tile{nil, {}} {
		a := State{Tiles: ts}
		g, e := captureGuardedWorld(a, nil)
		if e != nil {
			t.Fatal(e)
		}
		a.Tiles = []Tile{}
		ok, e := g.matches(a, nil)
		if e != nil || ok != (ts != nil) {
			t.Fatal("null vs empty")
		}
	}
}

// The guard skips encoding unchanged tiles only because this closed graph's
// wire encoder is total. Do not silently extend it to a fallible codec.
func TestTileGuardHasNoFallibleEncoders(t *testing.T) {
	var visit func(reflect.Type)
	visit = func(typ reflect.Type) {
		p := reflect.PointerTo(typ)
		if p.Implements(reflect.TypeFor[json.Marshaler]()) || p.Implements(reflect.TypeFor[encoding.TextMarshaler]()) {
			t.Fatalf("review custom encoder %s", typ)
		}
		switch typ.Kind() {
		case reflect.String, reflect.Bool, reflect.Int, reflect.Uint8, reflect.Uint16, reflect.Uint32:
			return
		case reflect.Pointer, reflect.Slice:
			visit(typ.Elem())
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				visit(typ.Field(i).Type)
			}
		default:
			t.Fatalf("review tile field %s", typ)
		}
	}
	visit(reflect.TypeFor[Tile]())
}

func BenchmarkGuardedHugeWorld(b *testing.B) {
	s := State{}
	for i := 0; i < 9800; i++ {
		id := strconv.Itoa(i)
		s.Tiles = append(s.Tiles, Tile{ID: id, Terrain: "plains", NativeEnvironment: &NativeCellEnvironment{TileID: id, Categories: &NativeCellCategories{}}, NativeCellObjects: &NativeCellObjects{TileID: id, Objects: []NativeCellObject{}}})
	}
	b.Run("wire", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			p, _ := nativeWorldRuntimeSnapshot(s, nil)
			q, _ := nativeWorldRuntimeSnapshot(s, nil)
			if !bytes.Equal(p, q) {
				b.Fatal("changed")
			}
		}
	})
	b.Run("guard", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			g, e := captureGuardedWorld(s, nil)
			if e != nil {
				b.Fatal(e)
			}
			if ok, e := g.matches(s, nil); !ok || e != nil {
				b.Fatal(e)
			}
		}
	})
}
