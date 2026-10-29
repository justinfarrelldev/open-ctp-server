package rules

import (
	"context"
	"fmt"
	"math"
)

const OriginalUnitActionStateVersion = "ctp2-2003-unit-action-state-v1"

func validateRuntimeUnitActions(runtime RuntimeRules) error {
	if runtime.UnitActionStateVersion == "" {
		return nil
	}
	if runtime.UnitActionStateVersion != OriginalUnitActionStateVersion || !runtime.Movement.Configured || runtime.Movement.RetailMovementVersion != 1 || runtime.Constants.SpecialActionMoveCost <= 0 || int64(runtime.Constants.SpecialActionMoveCost) > math.MaxInt32 {
		return fmt.Errorf("unsupported/incomplete native unit action policy")
	}
	return nil
}

// OriginalSpecialReadiness is UnitData::CanPerformSpecialAction's exact ordered
// predicate, with nil indicating unavailable own flags rather than false.
func OriginalSpecialReadiness(ctx context.Context, first *bool, movement, cost int, used, fought *bool) (ready, known bool, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				ready = false
				known = false
				err = cancelled
			}
		}
	}()
	if ctx == nil {
		return false, false, fmt.Errorf("native special readiness requires context")
	}
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	if movement < 0 || int64(movement) > math.MaxInt32 || cost <= 0 || int64(cost) > math.MaxInt32 {
		return false, false, fmt.Errorf("invalid actual special-action allowance/cost")
	}
	if first != nil && *first {
		return true, true, nil
	}
	restReady, restKnown := false, false
	if movement < cost || used != nil && *used || fought != nil && *fought {
		restKnown = true
	} else if used != nil && fought != nil {
		restReady = true
		restKnown = true
	}
	if first != nil {
		return restReady, restKnown, nil
	}
	if restReady && restKnown {
		return true, true, nil
	}
	return false, false, nil
}
