package engine

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestHumanSortGeometryReadPrefix(t *testing.T) {
	points := []nativeHumanSortPoint{{"d", 1, 1}, {"c", 0, 1}, {"a", 0, 0}, {"b", 1, 0}}
	grid := topology.Grid{Shape: topology.Flat, Width: 2, Height: 2}
	for _, tt := range []struct {
		name    string
		grid    topology.Grid
		replace nativeHumanSortPoint
		prefix  int
		wantErr string
	}{
		{"ok", grid, points[3], 4, ""},
		{"duplicate ID", grid, nativeHumanSortPoint{"a", 1, 0}, 3, ErrNativeSourceFrameUnavailable.Error()},
		{"duplicate coordinate", grid, nativeHumanSortPoint{"b", 0, 0}, 3, ErrNativeSourceFrameUnavailable.Error()},
		{"invalid token", grid, nativeHumanSortPoint{"\xff", 1, 0}, 3, ErrNativeSourceFrameUnavailable.Error()},
		{"negative", grid, nativeHumanSortPoint{"b", -1, 0}, 3, ErrNativeSourceFrameUnavailable.Error()},
		{"above height", grid, nativeHumanSortPoint{"b", 1, 2}, 3, ErrNativeSourceFrameUnavailable.Error()},
		{"rebound dimensions before duplicate", topology.Grid{Shape: topology.Donut, Width: 4, Height: 1}, nativeHumanSortPoint{"a", 1, 0}, 0, ErrNativeSourceFrameUnavailable.Error()},
		{"wrong area", topology.Grid{Shape: topology.Flat, Width: 2, Height: 3}, points[3], -1, ErrNativeSourceFrameUnavailable.Error()},
		{"bad shape", topology.Grid{Shape: "bad", Width: 2, Height: 2}, points[3], -1, `invalid map topology: shape="bad" dimensions=2x2`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rows := slices.Clone(points)
			rows[3] = tt.replace
			p := &NativeSourceHumanSortProvenance{Geometry: sealSortGeometry(rows), Grid: tt.grid}
			out, visible, err := p.routeObservation(State{}, "viewer")
			var msg string
			if err != nil {
				msg = err.Error()
			}
			if msg != tt.wantErr || (visible == nil) != (err != nil) || out.Topology != &p.Grid {
				t.Fatalf("error %v visible %v topology %p", err, visible, out.Topology)
			}
			var want []Tile
			if tt.prefix >= 0 {
				want = make([]Tile, 0, len(rows))
				for _, r := range rows[:tt.prefix] {
					want = append(want, Tile{ID: r.ID, X: r.X, Y: r.Y})
				}
			}
			if !reflect.DeepEqual(out.Tiles, want) || cap(out.Tiles) != cap(want) {
				t.Fatalf("incorrect partial tiles %+v cap %d", out.Tiles, cap(out.Tiles))
			}
		})
	}
}

func TestHumanSortGeometryReadCells(t *testing.T) {
	p := &NativeSourceHumanSortProvenance{
		Geometry: sealSortGeometry([]nativeHumanSortPoint{{"b", 1, 0}, {"a", 0, 0}}),
		Grid:     topology.Grid{Shape: topology.Flat, Width: 2, Height: 1},
		Cells:    []nativeHumanSortCell{{ID: "a", Terrain: "observed"}, {ID: "b", X: 1, Terrain: "river", NativeEnvironment: &NativeCellEnvironment{}}},
	}
	state := State{Tiles: []Tile{{ID: "a", Terrain: "live"}, {ID: "b", Terrain: "hidden"}}}
	out, visible, err := p.routeObservation(state, "viewer")
	if err == nil || err.Error() != "native cell environment binding/version/movement mismatch" || visible != nil || len(out.Tiles) != 2 || out.Tiles[1].Terrain != "" {
		t.Fatalf("partially painted before final cell: %+v %v", out.Tiles, err)
	}
	p.Cells = p.Cells[:1]
	a, v, err := p.routeObservation(state, "viewer")
	if err != nil || !v["a"] || v["b"] || a.Tiles[0].Terrain != "" || a.Tiles[1].Terrain != "observed" {
		t.Fatal(a.Tiles, v, err)
	}
	a.Tiles[0].ID = "changed"
	v["b"] = true
	b, w, err := p.routeObservation(state, "viewer")
	if err != nil || b.Tiles[0].ID != "b" || w["b"] {
		t.Fatal(b.Tiles, w, err)
	}
	p.Cells[0].X++
	if _, _, err := p.routeObservation(state, "viewer"); err != ErrNativeSourceFrameUnavailable {
		t.Fatal("admitted rebound cell", err)
	}
}

func TestHumanSortGeometryReadCannotClearRecord(t *testing.T) {
	p := &NativeSourceHumanSortProvenance{
		Geometry: sealSortGeometry([]nativeHumanSortPoint{{"record-tile", 0, 0}}),
		Grid:     topology.Grid{Shape: topology.Flat, Width: 1, Height: 1},
		Cells:    []nativeHumanSortCell{{ID: "record-tile", Terrain: "observed"}},
	}
	// A factory can call Clear even on unexported maps and slices. Keep both the
	// points and their derived facts immutable across this boundary.
	var clear func(reflect.Value)
	clear = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				clear(v.Elem())
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				clear(v.Field(i))
			}
		case reflect.Slice, reflect.Map:
			v.Clear()
		}
	}
	clear(reflect.ValueOf(p.Geometry))
	out, _, err := p.routeObservation(State{}, "viewer")
	if err != nil || len(out.Tiles) != 1 || out.Tiles[0].Terrain != "observed" {
		t.Fatal("changed shared geometry", err)
	}
}

func TestHumanSortGeometryReadMembership(t *testing.T) {
	g := sealSortGeometry([]nativeHumanSortPoint{{"archived", 0, 0}})
	for _, tc := range []struct {
		name   string
		attach func(*NativeSourceHumanSortProvenance)
	}{
		{"cell", func(p *NativeSourceHumanSortProvenance) {
			p.Cells = []nativeHumanSortCell{{ID: "live", Terrain: "land"}}
		}},
		{"unit", func(p *NativeSourceHumanSortProvenance) {
			p.Units = []nativeHumanSortUnit{{ID: "own", OwnerID: "viewer", TileID: "live", NativeMovement: &NativeUnitMovement{Version: NativeUnitMovementVersion}, NativeHealth: &NativeUnitHealth{Version: NativeUnitHealthVersion}}}
		}},
		{"blocker", func(p *NativeSourceHumanSortProvenance) {
			p.Blockers = []nativeHumanSortBlocker{{ID: "foreign", OwnerID: "other", TileID: "live"}}
		}},
		{"city", func(p *NativeSourceHumanSortProvenance) {
			p.Cities = []nativeHumanSortCity{{ID: "home", OwnerID: "viewer", TileID: "live"}}
			p.CityIDs = []string{"home"}
		}},
		{"fog", func(p *NativeSourceHumanSortProvenance) {
			p.Explored = []nativeHumanSortFog{{PlayerID: "viewer", Turn: 1, TileID: "live"}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := NativeSourceHumanSortProvenance{Geometry: g, Grid: topology.Grid{Shape: topology.Flat, Width: 1, Height: 1}}
			p.Callback.FrameTurn = 1
			tc.attach(&p)
			out, visible, err := p.routeObservation(State{Tiles: []Tile{{ID: "live"}}}, "viewer")
			if err != ErrNativeSourceFrameUnavailable || visible != nil || len(out.Units)+len(out.Cities)+len(out.Fog) != 0 {
				t.Fatal("admitted nonmember", err)
			}
		})
	}
}

func TestHumanSortGeometryReadRetainedBytes(t *testing.T) {
	const n = 9800
	caller := strings.Repeat("c", 2<<20) + "tile-zero"
	points := make([]nativeHumanSortPoint, n)
	idBytes := 0
	for i := range points {
		id := "tile-" + strconv.Itoa(i)
		if i == 0 {
			id = caller[len(caller)-len("tile-zero"):]
		}
		points[i] = nativeHumanSortPoint{id, i % 140, i / 140}
		idBytes += len(id)
	}
	g := sealSortGeometry(points)
	record := g.data.points
	if lastSortGeometry.Load() != g.data || unsafe.StringData(record.id(0)) == unsafe.StringData(points[0].ID) {
		t.Fatal("bounded entry missing or retaining caller ID storage")
	}
	// The three packed tables replace the old points array and cloned IDs;
	// uniqueness scratch and full mutable tiles must not remain in the record.
	if got, want := len(record.ids)+len(record.rows)+len(record.byID), idBytes+n*int(unsafe.Sizeof(points[0])); got > want {
		t.Fatalf("retained %d bytes vs %d before index", got, want)
	}
	p := NativeSourceHumanSortProvenance{Grid: topology.Grid{Shape: topology.Flat, Width: 140, Height: 70}, Geometry: g}
	bench := testing.Benchmark(func(b *testing.B) {
		for range b.N {
			if _, _, err := p.routeObservation(State{}, "viewer"); err != nil {
				b.Fatal(err)
			}
		}
	})
	// Allow allocator rounding, visibility, and the nation projection beyond the
	// required independent []Tile, but not another full set of point maps.
	if got, want := bench.AllocedBytesPerOp(), int64(n)*int64(unsafe.Sizeof(Tile{}))+128<<10; got > want {
		t.Fatalf("allocated %d bytes per geometry read (limit %d)", got, want)
	}
}

func BenchmarkCapturedHumanSortGeometryRead(b *testing.B) {
	s := capturedBatchState(b)
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil || slot.Work.HumanSort == nil {
			continue
		}
		h := slot.Work.HumanSort
		p := h.Provenance
		if p.Geometry.len() != 9800 {
			b.Fatal("requires Huge human capture")
		}
		var cp nativeSourceHumanAllocation
		if err = json.Unmarshal(h.Checkpoint.bytes(), &cp); err != nil {
			b.Fatal(err)
		}
		b.Run("observation", func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				if _, _, err := p.routeObservation(s, h.Callback.Actor); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("replay", func(b *testing.B) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if err := validateNativeSourceHumanSortProvenance(ctx, s, h.Callback.Actor, p, h.Callback, cp.Input, r); err != nil {
					b.Fatal(err)
				}
			}
		})
		return
	}
	b.Fatal("no human Sort in capture")
}
