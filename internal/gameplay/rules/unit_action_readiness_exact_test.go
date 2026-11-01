package rules

import (
	"context"
	"math"
	"testing"
)

func TestOriginalSpecialReadinessExactDoubleBoundary(t *testing.T) {
	first, used, fought := false, false, false
	for _, test := range []struct {
		movement float64
		want     bool
	}{{2.25, false}, {2.5, true}, {2.75, true}} {
		ready, known, err := OriginalSpecialReadinessExact(context.Background(), &first, test.movement, 2.5, &used, &fought)
		if err != nil || !known || ready != test.want {
			t.Fatal(test, ready, known, err)
		}
	}
	first = true
	if ready, known, err := OriginalSpecialReadinessExact(context.Background(), &first, 0, 2.5, nil, nil); err != nil || !known || !ready {
		t.Fatal("first move chronology", ready, known, err)
	}
	for _, bad := range []float64{-1, math.NaN(), math.Inf(1)} {
		if _, _, err := OriginalSpecialReadinessExact(context.Background(), nil, bad, 2.5, nil, nil); err == nil {
			t.Fatal("invalid MP accepted")
		}
	}
}
