package retail

import (
	"fmt"
	"math"
)

// RawPriorityForeignDistanceBounds proves an interval over an UNKNOWN foreign
// center, not an estimate of that center and not a source cache value. Raw
// priority is monotone in this one sqrt(distance) term; evaluating its public
// endpoints preserves float contribution, final truncation and clamp semantics.
// A caller may use the interval only with a separate task-selection invariance
// proof. It may not publish either endpoint as an observed exact raw priority.
func RawPriorityForeignDistanceBounds(weights PriorityWeights, facts PriorityFacts, maximumSquared float64) (Utility, Utility, error) {
	if facts.NoEligibleForeigner || facts.EnemySquaredDistance != 0 || !finite(maximumSquared) || maximumSquared < 0 || maximumSquared > math.MaxInt32 {
		return 0, 0, fmt.Errorf("invalid/contradictory foreign-distance bound")
	}
	near, err := RawPriority(weights, facts)
	if err != nil {
		return 0, 0, err
	}
	hypothetical := facts
	hypothetical.EnemySquaredDistance = maximumSquared
	far, err := RawPriority(weights, hypothetical)
	if err != nil {
		return 0, 0, err
	}
	return min(near, far), max(near, far), nil
}
