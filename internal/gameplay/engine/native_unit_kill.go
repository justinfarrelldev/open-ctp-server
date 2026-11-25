package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

type NativeUnitDeathCause string

const (
	NativeUnitDeathUnknown           NativeUnitDeathCause = "unknown"
	NativeUnitDeathDisbanded         NativeUnitDeathCause = "disbanded"
	NativeUnitDeathTransportDied     NativeUnitDeathCause = "transport-died"
	NativeUnitDeathNoMaterialSupport NativeUnitDeathCause = "no-material-support"
	NativeUnitDeathOutOfFuel         NativeUnitDeathCause = "out-of-fuel"
	NativeUnitDeathPollution         NativeUnitDeathCause = "pollution"
	NativeUnitDeathFlood             NativeUnitDeathCause = "flood"
	NativeUnitDeathIllegalCell       NativeUnitDeathCause = "illegal-cell"
	NativeUnitDeathSettle            NativeUnitDeathCause = "settle"
	NativeUnitDeathAttacked          NativeUnitDeathCause = "attacked"
	NativeUnitDeathDiedInAttack      NativeUnitDeathCause = "died-in-attack"
	NativeUnitDeathBombard           NativeUnitDeathCause = "bombard"
	NativeUnitDeathNuke              NativeUnitDeathCause = "nuke"
	NativeUnitDeathSingleUse         NativeUnitDeathCause = "single-use"
)

func validateNativeUnitDeathCause(state State, cause NativeUnitDeathCause, killer string) error {
	switch cause {
	case NativeUnitDeathUnknown:
		runtime, err := runtimeRulesForState(state)
		if err != nil {
			return err
		}
		if !nativeTradeEnabled(runtime) {
			return fmt.Errorf("unknown death cause requires the new source trade profile")
		}
	case NativeUnitDeathDisbanded, NativeUnitDeathTransportDied, NativeUnitDeathNoMaterialSupport, NativeUnitDeathOutOfFuel, NativeUnitDeathPollution, NativeUnitDeathFlood, NativeUnitDeathIllegalCell, NativeUnitDeathSettle, NativeUnitDeathNuke, NativeUnitDeathSingleUse:
	case NativeUnitDeathAttacked, NativeUnitDeathDiedInAttack, NativeUnitDeathBombard:
		if killer == "" {
			return fmt.Errorf("source combat death requires killer")
		}
	default:
		return fmt.Errorf("unsupported source unit death cause")
	}
	if killer != "" {
		if _, known := playerByIDValue(state, killer); !known {
			return fmt.Errorf("source death killer absent")
		}
	}
	return nil
}

type nativeUnitDeathStep struct {
	trader bool
	id     string
	finish bool
	cause  NativeUnitDeathCause
	killer string
}

// KillNativeUnit owns one whole trial. Prefix pollution is preflighted in actual
// ROOT-before-reverse-cargo order, never preapplied; public roster readers remain
// strict and cannot certify any intermediate departed-but-live pool reference.
func KillNativeUnit(ctx context.Context, state *State, id string, cause NativeUnitDeathCause, killer string) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("source unit death requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	trader := nativeTradeEnabled(runtime) && nativeTraderPresent(*state, id)
	if !nativeMaterialEnabled(runtime) && !trader || !runtime.PollutionDisabled && runtime.NativeUnitLifecyclePollution == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativeUnitDeathCause(*state, cause, killer); err != nil {
		return err
	}
	next, err := cloneOwnedState(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	if err := killNativeUnitInTrial(ctx, &next, id, cause, killer, runtime); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateState(next); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*state = next
	return nil
}
func prepareNativeUnitDeath(ctx context.Context, state State, id string, cause NativeUnitDeathCause, killer string, runtime *rules.RuntimeRules) ([]nativeUnitDeathStep, error) {
	physical, err := PrepareSourcePhysicalRosters(state)
	if err != nil {
		return nil, err
	}
	if _, err := PrepareSourceActorArmyRosters(state); err != nil {
		return nil, err
	}
	traderIDs, err := nativeTraderMembership(state)
	if err != nil {
		return nil, err
	}
	steps := []nativeUnitDeathStep{}
	stack := []nativeUnitDeathStep{{id: id, cause: cause, killer: killer}}
	seen := map[string]bool{}
	pollution := map[string]int64{}
	material := map[string]float64{}
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		step := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !step.finish {
			step.trader = traderIDs[step.id] != ""
		}
		steps = append(steps, step)
		if step.finish {
			continue
		}
		unit, known := unitByID(state, step.id)
		if !known || seen[step.id] {
			return nil, fmt.Errorf("missing/cyclic/reused source death reference")
		}
		seen[step.id] = true
		if !step.trader {
			ledger, p, _, err := nativeMaterialForActor(state, unit.OwnerID)
			if err != nil {
				return nil, err
			}
			if _, known := material[unit.OwnerID]; !known {
				material[unit.OwnerID] = ledger.Cost
			}
			if !ledger.IgnoreUnsupport {
				cost, err := nativeSupportCost(state, *unit, p.Level, runtime)
				if err != nil {
					return nil, err
				}
				material[unit.OwnerID] -= cost
				if !finiteNativeMaterial(material[unit.OwnerID]) {
					return nil, fmt.Errorf("source Unsupport prefix overflow")
				}
			}
		}
		if !runtime.PollutionDisabled {
			row, known := runtime.NativeUnitLifecyclePollution.Unit(unit.TypeID)
			if !known {
				return nil, ErrNativeEconomyUnavailable
			}
			if row.DeathPollution != 0 {
				value, known := pollution[unit.OwnerID]
				if !known {
					history, _, err := nativePlayerEcologyForCallback(ctx, &state, unit.OwnerID)
					if err != nil {
						return nil, err
					}
					value = history.EventHistory[0]
				}
				value += int64(row.DeathPollution)
				if value < math.MinInt32 || value > math.MaxInt32 {
					return nil, fmt.Errorf("source death pollution prefix exceeds signed32")
				}
				pollution[unit.OwnerID] = value
			}
		}
		stack = append(stack, nativeUnitDeathStep{id: step.id, finish: true, trader: step.trader, cause: step.cause, killer: step.killer})
		if unit.CargoCapacity > 0 {
			children, err := physical.Cargo(step.id)
			if err != nil {
				return nil, err
			}
			for _, child := range children {
				stack = append(stack, nativeUnitDeathStep{id: child, cause: NativeUnitDeathTransportDied})
			}
		}
	}
	return steps, nil
}
func killNativeUnitInTrial(ctx context.Context, state *State, id string, cause NativeUnitDeathCause, killer string, runtime *rules.RuntimeRules) error {
	steps, err := prepareNativeUnitDeath(ctx, *state, id, cause, killer, runtime)
	if err != nil {
		return err
	}
	departures := map[string]*nativePhysicalUnitDeparture{}
	traders := map[string]*nativeTraderDeparture{}
	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		unit, known := unitByID(*state, step.id)
		if !known {
			return ErrNativePhysicalOrderUnknown
		}
		if !step.finish {
			if !runtime.PollutionDisabled {
				row, known := runtime.NativeUnitLifecyclePollution.Unit(unit.TypeID)
				if !known {
					return ErrNativeEconomyUnavailable
				}
				if err := AdjustNativeEventPollution(ctx, state, unit.OwnerID, int32(row.DeathPollution)); err != nil {
					return err
				}
			}
			// Source Score::AddUnitLost is empty; the fresh legacy SLIC death lists
			// have no active registration writer (#if0 LinkTriggerSymbols). Neither
			// fact licenses skipping modern event/ordinary journals or real Unsupport.
			if step.trader {
				departure, err := nativeTraderUnitDeparting(state, step.id, runtime)
				if err != nil {
					return err
				}
				traders[step.id] = departure
				continue
			}
			visionRetired := nativeUnitVisionRetirement(state, *unit, runtime)
			departure, err := nativePhysicalUnitDeparting(state, step.id)
			if err != nil {
				return err
			}
			if visionRetired != nil {
				visionRetired()
			}
			departures[step.id] = departure
			continue
		}
		if departure := traders[step.id]; departure != nil {
			if err := nativeTraderUnitDepartureFinished(state, departure); err != nil {
				return err
			}
		} else {
			if err := nativePhysicalUnitDepartureFinished(state, departures[step.id]); err != nil {
				return err
			}
			leaveUnitArmy(state, step.id)
			if state.NativePhysicalOrderError != nil {
				return state.NativePhysicalOrderError
			}
		}
		owner := unit.OwnerID
		for n := range state.Units {
			if state.Units[n].ID == step.id {
				state.Units = append(state.Units[:n], state.Units[n+1:]...)
				break
			}
		}
		if !step.trader {
			recordNativePlayerAssetLoss(state, runtime, owner, step.killer, step.id, false)
			if state.NativePhysicalOrderError != nil {
				return state.NativePhysicalOrderError
			}
		}
	}
	return nil
}

// Actual ordinary callers already own a trial and pass their real request
// context/cause. Unsupported legacy void removal cannot silently bypass Kill.
func removeUnitAndCargoContext(ctx context.Context, state *State, id string, cause NativeUnitDeathCause, killer string, runtime *rules.RuntimeRules) error {
	if ctx == nil {
		return fmt.Errorf("source death callback requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if nativeMaterialEnabled(runtime) {
		if err := validateNativeUnitDeathCause(*state, cause, killer); err != nil {
			return err
		}
		if !runtime.PollutionDisabled && runtime.NativeUnitLifecyclePollution == nil {
			return ErrNativeEconomyUnavailable
		}
		return killNativeUnitInTrial(ctx, state, id, cause, killer, runtime)
	}
	removeUnitAndCargo(state, id)
	return state.NativePhysicalOrderError
}
