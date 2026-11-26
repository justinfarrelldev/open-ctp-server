package engine

import (
	"math"
	"testing"
)

func TestSourceGoalSequenceSet(t *testing.T) {
	var seen sourceGoalSequenceSet
	for _, id := range []uint64{1, 64, 65, maxNativeSourceGoals - 1, maxNativeSourceGoals, maxNativeSourceGoals + 1, math.MaxUint64} {
		if !seen.add(id) || seen.add(id) {
			t.Fatal("lost uniqueness", id)
		}
	}
	if n := testing.AllocsPerRun(20, func() {
		var s sourceGoalSequenceSet
		for i := uint64(1); i <= 3200; i++ {
			if !s.add(i) {
				t.Fatal(i)
			}
		}
	}); n > 1 {
		t.Fatalf("dense slot goals allocated %.0f times", n)
	}
}
