package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// DestroyNativeCity is the atomic, quiescent CITY-DEATH entry, never ownership
// transfer. In-flight annual/world callbacks use the private in-trial kernel:
// replacing their state underneath retained city/ecology pointers is unsafe.
func DestroyNativeCity(ctx context.Context, state *State, cityID string) error {
	if ctx == nil || state == nil {
		return ErrNativeEconomyUnavailable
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
	next, err := cloneOwnedState(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	if err := destroyNativeCityInTrial(ctx, &next, cityID, runtime); err != nil {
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

// Only an owning ordinary/annual/world trial calls this kernel. Source starvation
// may already have changed population1 to0: no public clone/normalization, fake
// population1 or intermediate canonical publication is allowed in that branch.
func destroyNativeCityInTrial(ctx context.Context, state *State, cityID string, runtime *rules.RuntimeRules) error {
	if ctx == nil || state == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	if !nativeWorldEcologyEnabled(runtime) {
		return ErrNativeEconomyUnavailable
	}
	city, known := cityByID(*state, cityID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	ids, err := SourceActorCityRoster(*state, city.OwnerID)
	if err != nil {
		return err
	}
	if !containsString(ids, cityID) {
		return ErrNativeEconomyUnavailable
	}
	if nativeRouteLifecycleSelected(runtime) {
		if err := nativeTradeHeader(*state, runtime); err != nil {
			return err
		}
		if err := validateNativeRouteLifecycle(*state, runtime); err != nil {
			return err
		}
	} else {
		for _, route := range state.TradeRoutes {
			if err := ctx.Err(); err != nil {
				return err
			}
			if route.SourceCityID == cityID || route.DestinationCityID == cityID {
				return fmt.Errorf("native city death requires actual trade endpoint/cell lifecycle")
			}
		}
	}
	wonders := []int{}
	for n, wonder := range state.Wonders {
		if err := ctx.Err(); err != nil {
			return err
		}
		if wonder.CityID == cityID && !wonder.Destroyed {
			if wonder.OwnerID != city.OwnerID {
				return fmt.Errorf("native city wonder ownership mismatch")
			}
			wonders = append(wonders, n)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// CityData::PrepareToRemove removes wonders BEFORE CityData destruction. A
	// dying free-route wonder must not exempt its payer from actual trader death.
	for _, index := range wonders {
		if err := destroyWonderAt(state, index, runtime); err != nil {
			return err
		}
	}
	if err := removeNativeCityTradeRoutesInTrial(ctx, state, cityID, NativeRouteRemovedCity, runtime); err != nil {
		return err
	}
	removeCityByID(state, cityID)
	if state.NativePhysicalOrderError != nil {
		return state.NativePhysicalOrderError
	}
	return ctx.Err()
}
