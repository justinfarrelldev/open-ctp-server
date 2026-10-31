package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

// MilitaryReadiness's actual retained ledger, not a snapshot-derived total.
// Cargo births add cost even though SetLevel's army-only RecalcCost excludes it.
type NativeReadinessMaterial struct {
	Cost            float64 `json:"cost"`
	IgnoreUnsupport bool    `json:"ignore_unsupport"`
	PercentLastTurn float64 `json:"percent_last_turn"`
}

func (p *NativeReadinessMaterial) UnmarshalJSON(raw []byte) error {
	type plain NativeReadinessMaterial
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeReadinessMaterial(next)
	return nil
}
func nativeMaterialEnabled(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.NativeReadiness != nil && runtime.NativeReadiness.Material != nil
}
func finiteNativeMaterial(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func validateNativeReadinessMaterialState(p *NativeReadinessState, runtime *rules.RuntimeRules) error {
	if p.Material == nil {
		return nil
	}
	if !nativeMaterialEnabled(runtime) || !finiteNativeMaterial(p.Material.Cost) || !finiteNativeMaterial(p.Material.PercentLastTurn) {
		return fmt.Errorf("invalid retained native readiness material")
	}
	return nil
}
func nativeMaterialForActor(state State, actor string) (*NativeReadinessMaterial, *NativeReadinessState, *rules.RuntimeRules, error) {
	_, p, runtime, err := nativeReadinessForActor(state, actor)
	if err != nil {
		return nil, nil, nil, err
	}
	if !nativeMaterialEnabled(runtime) || p.Material == nil || state.NativeSourcePreflight {
		return nil, nil, nil, ErrNativeEconomyUnavailable
	}
	return p.Material, p, runtime, nil
}
func nativeSupportCost(state State, unit Unit, level string, runtime *rules.RuntimeRules) (float64, error) {
	if !nativeMaterialEnabled(runtime) {
		return 0, ErrNativeEconomyUnavailable
	}
	professional, err := SourceUnitProfessional(state, unit.ID)
	if err != nil {
		return 0, err
	}
	if professional {
		return 0, nil
	}
	row, known := runtime.NativeReadiness.Material.Unit(unit.TypeID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	if row.NeedsNoSupport {
		return 0, nil
	}
	definition, known := runtime.Unit(unit.TypeID)
	if !known || definition.NativeHealth == nil || definition.NativeHealth.SourceSHA256 != runtime.NativeReadiness.Material.UnitSourceHash {
		return 0, ErrNativeEconomyUnavailable
	}
	nation := nationForID(&state, nationForPlayer(state, unit.OwnerID))
	if nation == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	government, known := runtime.NativeReadiness.Material.Government(nation.GovernmentID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	modifier := government.War
	if !definition.NativeHealth.SpecialForces {
		switch level {
		case "peace":
			modifier = government.Peace
		case "alert":
			modifier = government.Alert
		case "war":
		default:
			return 0, ErrNativeEconomyUnavailable
		}
	}
	cost := float64(row.ShieldHunger) * modifier
	cost -= cost * (float64(ownerWonderEffectSum(state, unit.OwnerID, EffectReduceReadinessCost)) / 100.0)
	cost *= government.Support
	if !finiteNativeMaterial(cost) {
		return 0, fmt.Errorf("native support cost overflow")
	}
	return cost, nil
}
func supportNativeReadinessUnit(state *State, unit Unit) error {
	return adjustNativeReadinessUnit(state, unit, false)
}
func unsupportNativeReadinessUnit(state *State, unit Unit) error {
	return adjustNativeReadinessUnit(state, unit, true)
}
func adjustNativeReadinessUnit(state *State, unit Unit, remove bool) error {
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if !nativeMaterialEnabled(runtime) {
		return nil
	}
	material, p, _, err := nativeMaterialForActor(*state, unit.OwnerID)
	if err != nil {
		return err
	}
	if remove && material.IgnoreUnsupport {
		return nil
	}
	cost, err := nativeSupportCost(*state, unit, p.Level, runtime)
	if err != nil {
		return err
	}
	if remove {
		cost = -cost
	}
	next := material.Cost + cost
	if !finiteNativeMaterial(next) {
		return fmt.Errorf("native retained support ledger overflow")
	}
	material.Cost = next
	return nil
}
func recalculateNativeReadinessMaterial(state State, actor, level string, runtime *rules.RuntimeRules) (float64, error) {
	if _, _, _, err := nativeMaterialForActor(state, actor); err != nil {
		return 0, err
	}
	ids, err := SourceActorArmyRoster(state, actor)
	if err != nil {
		return 0, err
	}
	cost := 0.0
	for _, id := range ids {
		army, known := armyByID(&state, id)
		if !known {
			return 0, ErrNativeArmyRosterUnknown
		}
		for _, id := range army.UnitIDs {
			unit, known := unitByID(state, id)
			if !known {
				return 0, ErrNativeArmyRosterUnknown
			}
			part, err := nativeSupportCost(state, *unit, level, runtime)
			if err != nil {
				return 0, err
			}
			cost += part
			if !finiteNativeMaterial(cost) {
				return 0, fmt.Errorf("native RecalcCost overflow")
			}
		}
	}
	return cost, nil
}

// Unit::SetIsProfessional(TRUE), distinct from the driver's UnitData primitive.
// RegisterProfessionalChange Unsupports BEFORE setting the single live flag.
func SetNativeUnitProfessional(ctx context.Context, state *State, id string) error {
	if ctx == nil || state == nil {
		return ErrNativeUnitHealthUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	professional, err := SourceUnitProfessional(*state, id)
	if err != nil {
		return err
	}
	if professional {
		return nil
	}
	next, err := cloneOwnedState(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	unit, _ := unitByID(next, id)
	if err := unsupportNativeReadinessUnit(&next, *unit); err != nil {
		return err
	}
	if err := MarkNativeUnitProfessional(ctx, &next, id); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateState(next); err != nil {
		return err
	}
	*state = next
	return nil
}

func transferNativeReadinessUnit(state *State, before, after Unit) error {
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if !nativeMaterialEnabled(runtime) || before.OwnerID == after.OwnerID {
		return nil
	}
	old, oldReadiness, _, err := nativeMaterialForActor(*state, before.OwnerID)
	if err != nil {
		return err
	}
	next, nextReadiness, _, err := nativeMaterialForActor(*state, after.OwnerID)
	if err != nil {
		return err
	}
	oldCost := 0.0
	if !old.IgnoreUnsupport {
		oldCost, err = nativeSupportCost(*state, before, oldReadiness.Level, runtime)
		if err != nil {
			return err
		}
	}
	newCost, err := nativeSupportCost(*state, after, nextReadiness.Level, runtime)
	if err != nil {
		return err
	}
	if !finiteNativeMaterial(old.Cost-oldCost) || !finiteNativeMaterial(next.Cost+newCost) {
		return fmt.Errorf("native ownership support ledger overflow")
	}
	old.Cost -= oldCost
	next.Cost += newCost
	return nil
}
