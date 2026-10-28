package retail

import (
	"context"
	"reflect"
	"sync"
	"testing"
)

func TestAnalysisGridConcurrentRelaxationsOwnScratch(t *testing.T) {
	// Review invariant: unlike the source static scratch valarray/destructor,
	// simultaneous observer analyses and old snapshots cannot invalidate each other.
	grid, err := NewAnalysisGrid(AnalysisGridConfig{Width: 5, Height: 5, Resolution: 1, WrapX: true}, []AnalysisGridSeed{{X: 0, Y: 0, Value: 100}})
	if err != nil {
		t.Fatal(err)
	}
	expected, err := grid.Relax(context.Background(), 3, .8)
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for worker := 0; worker < 12; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			next, err := grid.Relax(context.Background(), 3, .8)
			if err != nil {
				t.Error(err)
				return
			}
			if !reflect.DeepEqual(next.Values(), expected.Values()) {
				t.Error("shared analysis scratch changed results")
			}
			values := next.Values()
			values[0] = 0
		}()
	}
	wait.Wait()
	if value, _ := grid.At(0, 0); value != 100 {
		t.Fatal("concurrent analyses changed source")
	}
}
func TestAnalysisGridCancellationDuringRelaxationDiscardsWork(t *testing.T) {
	// Existing deterministic cancellation context becomes canceled after the first
	// check. Even admitted computation cannot return a partially relaxed grid.
	grid, err := NewAnalysisGrid(AnalysisGridConfig{Width: 5, Height: 5, Resolution: 1}, []AnalysisGridSeed{{Value: 100}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &cancelAfterFirstCheck{Context: context.Background()}
	if next, err := grid.Relax(ctx, 1, .8); err == nil || next != nil {
		t.Fatal("cancelled partial relaxation returned")
	}
	if value, _ := grid.At(0, 0); value != 100 {
		t.Fatal("cancelled computation changed source")
	}
}
