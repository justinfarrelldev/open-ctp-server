package engine

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestAnnualCellIndexDoesNotSnapshotTheMap(t *testing.T) {
	s, r := nativePipelineState(t)
	if err := advancePeaceMovement(&s, r); err != nil {
		t.Fatal(err)
	}
	live, err := newNativeAnnualContext(context.Background(), &s, r)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := newNativeEconomicInspectorContext(context.Background(), s, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := [2]int{s.Tiles[0].X, s.Tiles[0].Y}
	before := s.Tiles[0].Terrain
	s.Tiles[0].Terrain = "changed"
	old, ok := reader.tileAt(p)
	if !ok || old.Terrain != before {
		t.Fatal("standalone inspector lost the snapshot it promised")
	}
	current, ok := live.inspector.tileAt(p)
	if !ok || current.Terrain != "changed" {
		t.Fatal("annual reader failed to follow actual tile changes")
	}
	if len(live.inspector.coordinates) != 0 {
		t.Fatalf("annual reader built an unused %d-cell terrain snapshot", len(live.inspector.coordinates))
	}
}

// Target the poll between snapshot construction and the live index. Don't
// bind the regression to the number of unrelated city/timer/catalog polls.
type annualIndexPoll struct {
	context.Context
	change func()
}

func (ctx *annualIndexPoll) Err() error {
	if ctx.change != nil {
		pc, _, _, _ := runtime.Caller(1)
		if strings.HasSuffix(runtime.FuncForPC(pc).Name(), ".newNativeAnnualContext") {
			ctx.change()
			ctx.change = nil
		}
	}
	return nil
}
func TestAnnualCellIndexBorrowedWorldCanChangeBetweenScans(t *testing.T) {
	s, r := nativePipelineState(t)
	if err := advancePeaceMovement(&s, r); err != nil {
		t.Fatal(err)
	}
	s.Tiles = append(s.Tiles, Tile{ID: "old", X: 500, Y: 200})
	last := &s.Tiles[len(s.Tiles)-1]
	ctx := &annualIndexPoll{context.Background(), func() { last.ID = "new"; last.X = 700 }}
	live, err := newNativeAnnualContext(ctx, &s, r)
	if err != nil {
		t.Fatal(err)
	}
	old := live.inspector.coordinates[[2]int{500, 200}]
	current, ok := live.inspector.tileAt([2]int{700, 200})
	if ctx.change != nil || old.ID != "old" || !ok || current.ID != "new" {
		t.Fatal("borrowed rebuild lost the change between scans")
	}
}
func BenchmarkCapturedAnnualCellIndex(b *testing.B) {
	path := os.Getenv("CTP_ECONOMY_RUN_ENTRY_CAPTURE")
	if path == "" {
		b.Skip("set captured country AllCities input")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	var s State
	if err = json.Unmarshal(raw, &s); err != nil {
		b.Fatal(err)
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{{"snapshot-and-live", context.WithValue(context.Background(), struct{}{}, 1)}, {"live", context.Background()}} {
		b.Run(tc.name, func(b *testing.B) {
			state, err := copyOwnedStateFields(s)
			if err != nil {
				b.Fatal(err)
			}
			build := func() {
				if _, err := newNativeAnnualContext(tc.ctx, &state, r, s.NativeSourceTurn.Actor); err != nil {
					b.Fatal(err)
				}
			}
			build()
			b.ReportAllocs()
			b.ResetTimer()
			for n := 0; n < b.N; n++ {
				build()
			}
		})
	}
}

func TestAnnualCellIndexRejectsDuplicateCoordinates(t *testing.T) {
	s, r := nativePipelineState(t)
	s.Tiles = append(s.Tiles, s.Tiles[0])
	for _, ctx := range []context.Context{context.Background(), context.WithValue(context.Background(), struct{}{}, 1)} {
		_, err := newNativeAnnualContext(ctx, &s, r)
		if err == nil || err.Error() != "duplicate native economic cell" {
			t.Fatalf("duplicate map: %v", err)
		}
	}
}
