package engine

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This is ordinary shared mechanics, gated by an explicit immutable per-command
// binding. It must not become an AI-only payment, readiness or movement store.
func spendBoundOriginalOrderMove(unit *Unit, runtime *rules.RuntimeRules, payment rules.OriginalOrderPayment) error {
	if unit == nil || runtime == nil || runtime.UnitActionStateVersion != rules.OriginalUnitActionStateVersion {
		return errors.New("native ordinary action policy is unavailable")
	}
	// Fuel-limited special-actor deduction/refill/crash sequencing is not yet
	// implemented by this flat nonfuel party profile. Reject rather than silently
	// granting fuel or borrowing the legacy movement-only special-spend helper.
	if hasEffect(unit.Effects, EffectNoFuelThenCrash) {
		return errors.New("fuel-limited native special order is unsupported")
	}
	var used, fought *bool
	if unit.ActionState != nil {
		used, fought = unit.ActionState.UsedSpecial, unit.ActionState.Fought
	}
	ready, known, err := rules.OriginalSpecialReadiness(context.Background(), unit.FirstMove, unit.Movement, runtime.Constants.SpecialActionMoveCost, used, fought)
	if err != nil {
		return err
	}
	if !known || !ready {
		return errors.New("special action is not authorized")
	}
	// UnitData::DeductMoveCost clamps after the native FIRST_MOVE/current
	// readiness-threshold predicate; order Move is NOT that threshold.
	unit.Movement = max(0, unit.Movement-payment.Move)
	spent := false
	unit.FirstMove = &spent
	markUnitSpecialAction(unit, runtime)
	return nil
}
