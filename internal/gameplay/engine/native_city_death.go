package engine

import (
	"context"
	"fmt"
)

// DestroyNativeCity is the selected source CITY-DEATH kernel, never ownership
// transfer. The ordinary caller owns its command/phase trial. All fallible and
// cancellable preflight finishes before wonder/order/city mutations publish.
func DestroyNativeCity(ctx context.Context, state *State, cityID string) error {
	if ctx == nil || state == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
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
	// Source endpoint/cell route callbacks need actual source encounter order.
	// Unrelated routes do not make this city's known no-route death unavailable.
	for _, route := range state.TradeRoutes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if route.SourceCityID == cityID || route.DestinationCityID == cityID {
			return fmt.Errorf("native city death requires actual trade endpoint/cell lifecycle")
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
	for _, index := range wonders {
		state.Wonders[index].Destroyed = true
	}
	removeCityByID(state, cityID)
	return nil
}
