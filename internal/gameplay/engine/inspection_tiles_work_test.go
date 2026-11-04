package engine

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func inspectionWorkWorld() State {
	state := fixtureState()
	state.Tiles = nil
	for i := 0; i < 9800; i++ {
		state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprint(i), X: i % 100, Y: i / 100, Terrain: TerrainPlains, Open: true})
	}
	return state
}
func TestPreparedTileInspectionIndexesOnlyRequestedCurrentHandles(t *testing.T) {
	inspector, err := NewInspector(inspectionWorkWorld())
	if err != nil {
		t.Fatal(err)
	}
	want := inspector.Tile("9799")
	ids := []string{"9799", "missing", "9799"}
	if err := inspector.PrepareTileInspections(context.Background(), ids); err != nil {
		t.Fatal(err)
	}
	if len(inspector.inspectionTiles) != 1 {
		t.Fatal("bounded tile query retained unrelated world index", len(inspector.inspectionTiles))
	}
	ids[0] = "different"
	if got := inspector.Tile("9799"); !reflect.DeepEqual(got, want) {
		t.Fatal("prepared inspection differs from direct current mechanics", got, want)
	}
	if inspector.EffectiveTerrain("9799") != TerrainPlains || inspector.EffectiveTerrain("missing") != "" {
		t.Fatal("prepared terrain read differs from actual shared terrain lookup")
	}
	if inspector.Tile("missing") != nil {
		t.Fatal("missing requested handle became a fabricated tile")
	}
	if inspector.Tile("0") == nil {
		t.Fatal("bounded preparation suppressed unprepared direct lookup")
	}
}
func TestPreparedTileInspectionCancelledPreparationPublishesNoPartialIndex(t *testing.T) {
	inspector, err := NewInspector(inspectionWorkWorld())
	if err != nil {
		t.Fatal(err)
	}
	ctx := &inspectorCancelContext{Context: context.Background()}
	if err := inspector.PrepareTileInspections(ctx, []string{"0", "9799"}); !errors.Is(err, context.Canceled) || len(inspector.inspectionTiles) != 0 {
		t.Fatal("cancelled partial inspection index published", err)
	}
	if err := inspector.PrepareTileInspections(context.Background(), []string{"0", "9799"}); err != nil || len(inspector.inspectionTiles) != 2 {
		t.Fatal("cancellation poisoned later preparation", err)
	}
}
func TestPreparedTileInspectionConcurrentDisjointQueriesRetainAllOwnedIndices(t *testing.T) {
	inspector, err := NewInspector(inspectionWorkWorld())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := fmt.Sprint(n)
			if err := inspector.PrepareTileInspections(context.Background(), []string{id}); err != nil {
				t.Error(err)
				return
			}
			if inspector.Tile(id) == nil {
				t.Errorf("prepared %s missing", id)
			}
		}(n)
	}
	wg.Wait()
	if len(inspector.inspectionTiles) != 16 {
		t.Fatal("concurrent publication lost disjoint targets", len(inspector.inspectionTiles))
	}
}
func TestOversizedInspectionPreparationRetainsUncachedCompatibility(t *testing.T) {
	inspector, err := NewInspector(inspectionWorkWorld())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, (1<<20)+1)
	if err := inspector.PrepareTileInspections(context.Background(), ids); err != nil {
		t.Fatal("optimization capacity changed legacy inspection availability", err)
	}
	if len(inspector.inspectionTiles) != 0 || inspector.Tile("9799") == nil {
		t.Fatal("oversized preparation allocated a world cache or disabled ordinary lookup")
	}
}

func BenchmarkPreparedInspectionTiles9800(b *testing.B) {
	state := inspectionWorkWorld()
	ids := make([]string, 100)
	for i := range ids {
		ids[i] = fmt.Sprint(9700 + i)
	}
	for _, prepared := range []bool{false, true} {
		b.Run(fmt.Sprint(prepared), func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				inspector, err := NewInspector(state)
				if err != nil {
					b.Fatal(err)
				}
				if prepared {
					if err := inspector.PrepareTileInspections(context.Background(), ids); err != nil {
						b.Fatal(err)
					}
				}
				for _, id := range ids {
					if inspector.Tile(id) == nil {
						b.Fatal("known tile unavailable")
					}
				}
			}
		})
	}
}
