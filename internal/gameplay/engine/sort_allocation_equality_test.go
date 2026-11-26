package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"math"
	"reflect"
	"slices"
	"testing"
)

func TestSortAllocationRowsMatchDeepEquality(t *testing.T) {
	goals := []retail.AllocationGoal{{ID: "a"}, {ID: "b", Needed: retail.Strength{Attack: math.NaN()}}}
	for _, a := range [][]retail.AllocationGoal{nil, {}, goals, goals[:1], slices.Clone(goals)} {
		for _, b := range [][]retail.AllocationGoal{nil, {}, goals, goals[:1], slices.Clone(goals)} {
			if equalFlatSortRows(a, b) != reflect.DeepEqual(a, b) {
				t.Fatal(a, b)
			}
		}
	}
	a := retail.AllocationInput{Goals: goals}
	b := a
	b.ResetPrior = true
	if equalSortAllocationInput(a, b) {
		t.Fatal("skipped non-row field")
	}
	b = a
	b.Goals = slices.Clone(a.Goals)
	if equalSortAllocationInput(a, b) {
		t.Fatal("different NaN rows")
	}
}
func BenchmarkSortAllocationEquality(b *testing.B) {
	a := retail.AllocationInput{Goals: make([]retail.AllocationGoal, 392)}
	for i := range a.Goals {
		a.Goals[i].Sequence = uint64(i)
	}
	other := a
	other.Goals = slices.Clone(a.Goals)
	for _, tc := range []struct {
		name string
		cmp  func(retail.AllocationInput, retail.AllocationInput) bool
	}{{"reflect", func(a, b retail.AllocationInput) bool { return reflect.DeepEqual(a, b) }}, {"rows", equalSortAllocationInput}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if !tc.cmp(a, other) {
					b.Fatal("mismatch")
				}
			}
		})
	}
}
