package retail

import (
	"context"
	"testing"
)

func TestRallyCostPreservesNeededStrengthObservationConfidence(t *testing.T) {
	needed := GoalStrengthObservation{Strength: Strength{Value: 100}, Known: true, Estimated: true}
	result, err := AssessRallyCost(context.Background(), 13, 301, needed)
	if err != nil || !result.Known || !result.Value || !result.Estimated {
		t.Fatal("estimated needed goal value was certified as exact rally expense")
	}
	result, err = AssessRallyCost(context.Background(), 12, 99999, needed)
	if err != nil || !result.Known || result.Value || result.Estimated {
		t.Fatal("native unit-count short circuit consumed irrelevant target estimates")
	}
}
