package retail

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestAnalysisGridSourceAttenuationAndBoundaryCorrection(t *testing.T) {
	// Source: MapGrid<sint32>::Relax, active implementation. The neighbor max
	// first truncates after *=0.41 (double), then after *=coefficient (float32).
	// AI-016: wrapping follows pinned geometry, not unconditional source torus.
	for _, tc := range []struct {
		name   string
		config AnalysisGridConfig
		cycles int
		seed   int64
		want   []int64
	}{
		{"flat", AnalysisGridConfig{Width: 4, Height: 1, Resolution: 1}, 1, 100, []int64{100, 32, 0, 0}},
		{"wrap-x", AnalysisGridConfig{Width: 4, Height: 1, Resolution: 1, WrapX: true}, 1, 100, []int64{100, 32, 0, 32}},
		{"two-cycles", AnalysisGridConfig{Width: 4, Height: 1, Resolution: 1, WrapX: true}, 2, 100, []int64{100, 32, 10, 32}},
		{"two-stage-truncation", AnalysisGridConfig{Width: 2, Height: 1, Resolution: 1}, 1, 29, []int64{29, 8}},
		// 12787515*.41 -> int5242881; float32 product rounds to4194305,
		// whereas retaining a double product until final truncation yields4194304.
		{"float32-product-rounding", AnalysisGridConfig{Width: 2, Height: 1, Resolution: 1}, 1, 12787515, []int64{12787515, 4194305}},
		{"vertical-flat", AnalysisGridConfig{Width: 1, Height: 4, Resolution: 1}, 1, 100, []int64{100, 32, 0, 0}},
		{"wrap-y", AnalysisGridConfig{Width: 1, Height: 4, Resolution: 1, WrapY: true}, 1, 100, []int64{100, 32, 0, 32}},
		{"diagonal-same-source-weight", AnalysisGridConfig{Width: 2, Height: 2, Resolution: 1}, 1, 100, []int64{100, 32, 32, 32}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			grid, err := NewAnalysisGrid(tc.config, []AnalysisGridSeed{{X: 0, Y: 0, Value: tc.seed}})
			if err != nil {
				t.Fatal(err)
			}
			relaxed, err := grid.Relax(context.Background(), tc.cycles, .8)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(relaxed.Values(), tc.want) {
				t.Fatalf("relaxation=%v want %v", relaxed.Values(), tc.want)
			}
			if grid.Values()[0] != tc.seed || len(grid.Values()) > 1 && grid.Values()[1] != 0 {
				t.Fatal("relaxation changed source")
			}
		})
	}
}
func TestAnalysisGridCeilResolutionOwnershipAndRebuild(t *testing.T) {
	// AI-016: positive resolution larger than a dimension still has one cell;
	// exact divisibility creates no padded phantom cells. Duplicate source points
	// sum before relaxation, and external arrays never own the internal state.
	seeds := []AnalysisGridSeed{{X: 0, Y: 0, Value: 10}, {X: 1, Y: 0, Value: 20}, {X: 4, Y: 2, Value: 40}}
	grid, err := NewAnalysisGrid(AnalysisGridConfig{Width: 5, Height: 3, Resolution: 2}, seeds)
	if err != nil {
		t.Fatal(err)
	}
	if got := grid.Values(); !reflect.DeepEqual(got, []int64{30, 0, 0, 0, 0, 40}) {
		t.Fatalf("coarse grid=%v", got)
	}
	if value, ok := grid.At(1, 1); !ok || value != 30 {
		t.Fatal("coordinate lookup wrong")
	}
	if _, ok := grid.At(5, 0); ok {
		t.Fatal("invalid coordinate wrapped during lookup")
	}
	stats := grid.Stats()
	if stats.Total != 70 || stats.SeedCount != 3 || stats.SeedMinimum != 10 || stats.SeedMaximum != 40 || stats.Maximum != 40 || !stats.HasSeeds {
		t.Fatalf("stats=%+v", stats)
	}
	seeds[0].Value = 999
	values := grid.Values()
	values[0] = 999
	if value, _ := grid.At(0, 0); value != 30 {
		t.Fatal("grid aliases caller")
	}
	one, err := NewAnalysisGrid(AnalysisGridConfig{Width: 1, Height: 1, Resolution: 100}, nil)
	if err != nil || len(one.Values()) != 1 {
		t.Fatalf("small map=%v %v", one, err)
	}
	exact, err := NewAnalysisGrid(AnalysisGridConfig{Width: 4, Height: 2, Resolution: 2}, nil)
	if err != nil || len(exact.Values()) != 2 {
		t.Fatalf("exact dimensions=%v %v", exact, err)
	}
	relaxed, err := grid.Relax(context.Background(), 2, .8)
	if err != nil {
		t.Fatal(err)
	}
	rebuilt, err := NewAnalysisGrid(grid.Config(), []AnalysisGridSeed{{X: 0, Y: 0, Value: 30}, {X: 4, Y: 2, Value: 40}})
	if err != nil {
		t.Fatal(err)
	}
	rebuilt, err = rebuilt.Relax(context.Background(), 2, .8)
	if err != nil || !reflect.DeepEqual(relaxed.Values(), rebuilt.Values()) {
		t.Fatal("rebuild relaxation differs")
	}
}
func TestAnalysisGridRejectsZeroValueWithoutPanic(t *testing.T) {
	var grid AnalysisGrid
	if _, err := grid.Relax(context.Background(), 1, .8); err == nil {
		t.Fatal("zero-value grid admitted")
	}
}

func TestAnalysisGridRejectsInvalidInputsAndHonorsCancellation(t *testing.T) {
	for _, config := range []AnalysisGridConfig{{}, {Width: 1, Height: 1}, {Width: -1, Height: 1, Resolution: 1}, {Width: math.MaxInt, Height: math.MaxInt, Resolution: 1}, {Width: MaxAnalysisGridCells + 1, Height: 1, Resolution: 1}} {
		if _, err := NewAnalysisGrid(config, nil); err == nil {
			t.Fatal("invalid grid admitted")
		}
	}
	good := AnalysisGridConfig{Width: 2, Height: 2, Resolution: 1}
	for _, seeds := range [][]AnalysisGridSeed{{{X: -1, Value: 1}}, {{X: 2, Value: 1}}, {{Value: -1}}, {{Value: math.MaxInt32 + 1}}, {{Value: math.MaxInt32}, {Value: 1}}} {
		if _, err := NewAnalysisGrid(good, seeds); err == nil {
			t.Fatal("invalid/overflowing grid seed accepted")
		}
	}
	grid, err := NewAnalysisGrid(good, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, coefficient := range []float32{-1, 2, float32(math.NaN()), float32(math.Inf(1))} {
		if _, err := grid.Relax(context.Background(), 1, coefficient); err == nil {
			t.Fatal("invalid coefficient accepted")
		}
	}
	if _, err := grid.Relax(context.Background(), -1, .8); err == nil {
		t.Fatal("negative cycles accepted")
	}
	if _, err := grid.Relax(context.Background(), MaxAnalysisGridWork+1, .8); err == nil {
		t.Fatal("unbounded work admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := grid.Relax(ctx, 1, .8); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
	if grid.Stats().HasSeeds {
		t.Fatal("empty stats imply observed values")
	}
}
