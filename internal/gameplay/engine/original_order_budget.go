package engine

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This is ordinary shared mechanics, gated by an explicit immutable per-command
// binding. It must not become an AI-only payment, readiness or movement store.
func spendBoundOriginalOrderMove(state *State, unit *Unit, runtime *rules.RuntimeRules, payment rules.OriginalOrderPayment) error {
	if unit == nil || runtime == nil || runtime.UnitActionStateVersion != rules.OriginalUnitActionStateVersion {
		return errors.New("native ordinary action policy is unavailable")
	}
	// Fuel-limited special-actor deduction/refill/crash sequencing is not yet
	// implemented by these nonfuel special-action profiles. Reject rather than silently
	// granting fuel or borrowing the legacy movement-only special-spend helper.
	if hasEffect(unit.Effects, EffectNoFuelThenCrash) {
		return errors.New("fuel-limited native special order is unsupported")
	}
	if unit.TransportID != "" {
		return errors.New("cargo native special execution is unsupported")
	}
	if err := validateNativeExecutingArmyReadiness(state, unit, runtime); err != nil {
		return err
	}
	// UnitData::DeductMoveCost clamps after the native FIRST_MOVE/current
	// readiness-threshold predicate; order Move is NOT that threshold.
	if err := deductUnitMovement(unit, payment.Move); err != nil {
		return err
	}
	spent := false
	unit.FirstMove = &spent
	markUnitSpecialAction(unit, runtime)
	return nil
}

// ExecuteOrder's guard is ALL top-level members, unlike TestOrderHere's any
// eligible ready actor. Only the actual acting unit pays the order Move.
func validateNativeExecutingArmyReadiness(state *State, actor *Unit, runtime *rules.RuntimeRules) error {
	readyUnit := func(unit *Unit) error {
		var used, fought *bool
		if unit.ActionState != nil {
			used, fought = unit.ActionState.UsedSpecial, unit.ActionState.Fought
		}
		var ready, known bool
		var err error
		if unit.NativeMovement != nil {
			current, movementErr := CurrentUnitMovement(*unit)
			if movementErr != nil {
				return movementErr
			}
			cost, costKnown := runtime.NativeActionContext.Float("SPECIAL_ACTION_MOVE_COST")
			if !costKnown {
				return ErrNativeUnitMovementUnavailable
			}
			ready, known, err = rules.OriginalSpecialReadinessExact(context.Background(), unit.FirstMove, current, cost, used, fought)
		} else {
			ready, known, err = rules.OriginalSpecialReadiness(context.Background(), unit.FirstMove, unit.Movement, runtime.Constants.SpecialActionMoveCost, used, fought)
		}
		if err != nil {
			return err
		}
		if !known || !ready {
			return errors.New("special action is not authorized")
		}
		return nil
	}
	if actor.ArmyID == "" {
		return readyUnit(actor)
	}
	army, ok := armyByID(state, actor.ArmyID)
	if !ok || army.OwnerID != actor.OwnerID || len(army.UnitIDs) == 0 {
		return errors.New("native execution army is unavailable")
	}
	expected := make(map[string]bool, len(army.UnitIDs))
	for _, id := range army.UnitIDs {
		expected[id] = true
	}
	if !expected[actor.ID] {
		return errors.New("native acting unit is not in execution army")
	}
	seen := 0
	// One canonical-unit pass, not one full-world lookup per army member.
	for index := range state.Units {
		unit := &state.Units[index]
		if unit.ArmyID != actor.ArmyID {
			continue
		}
		if !expected[unit.ID] || unit.OwnerID != actor.OwnerID || unit.TransportID != "" {
			return errors.New("native execution army membership disagrees")
		}
		if err := readyUnit(unit); err != nil {
			return err
		}
		seen++
	}
	if seen != len(expected) {
		return errors.New("native execution army members are missing")
	}
	return nil
}
