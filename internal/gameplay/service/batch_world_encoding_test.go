package service

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestBatchCanonicalStateAdmission(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*engine.State)
	}{
		{"valid", func(s *engine.State) {
			s.Tiles = []engine.Tile{{ID: "z", X: 1, Terrain: engine.TerrainPlains}, {ID: "a", Terrain: engine.TerrainPlains}}
		}},
		{"preflight", func(s *engine.State) { s.NativeSourcePreflight = true }},
		{"invalid-state", func(s *engine.State) { s.SchemaVersion = -1 }},
		{"invalid-audit", func(s *engine.State) { s.Audit.UpdatedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testState()
			tc.change(&s)
			want, oldErr := engine.CanonicalStateJSON(s)
			encode, err := engine.PrepareBatchStateSnapshot(s)
			if tc.name != "valid" {
				if oldErr == nil || err == nil || oldErr.Error() != err.Error() || encode != nil {
					t.Fatalf("old %v, batch %v", oldErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := encode.CanonicalJSON()
			if err != nil || !bytes.Equal(want, got) {
				t.Fatalf("final canonical mismatch: %v", err)
			}
		})
	}
}

func BenchmarkBatchWorldEncoding(b *testing.B) {
	s := testState()
	for i := 0; i < 9800; i++ {
		s.Tiles = append(s.Tiles, engine.Tile{ID: fmt.Sprintf("tile-%05d", i), X: i, Terrain: engine.TerrainPlains})
	}
	for _, mode := range []string{"eager", "final-only"} {
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			for j := 0; j < b.N; j++ {
				for i := 0; i < 5; i++ {
					var err error
					if mode == "eager" {
						_, err = engine.CanonicalStateJSON(s)
					} else {
						var encode *engine.BatchStateSnapshot
						encode, err = engine.PrepareBatchStateSnapshot(s)
						if err == nil && i == 4 {
							_, err = encode.CanonicalJSON()
						}
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

// The admission pass omits this graph only because encoding/json cannot fail
// for any value in it. Fail closed on recursion, a new codec or fallible leaf.
func TestBatchWorldTileEncodingIsInfallible(t *testing.T) {
	path := map[reflect.Type]bool{}
	var check func(reflect.Type)
	check = func(typ reflect.Type) {
		if path[typ] {
			t.Fatalf("recursive JSON type %s", typ)
		}
		path[typ] = true
		defer delete(path, typ)
		if typ == reflect.TypeFor[json.Number]() {
			t.Fatalf("fallible number %s", typ)
		}
		for _, codec := range []reflect.Type{reflect.TypeFor[json.Marshaler](), reflect.TypeFor[encoding.TextMarshaler]()} {
			if typ.Implements(codec) || reflect.PointerTo(typ).Implements(codec) {
				t.Fatalf("custom encoder %s", typ)
			}
		}
		switch typ.Kind() {
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				check(typ.Field(i).Type)
			}
		case reflect.Pointer, reflect.Slice, reflect.Array:
			check(typ.Elem())
		case reflect.Bool, reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		default:
			t.Fatalf("unchecked JSON type %s", typ)
		}
	}
	check(reflect.TypeOf(engine.State{}.Tiles))
}
