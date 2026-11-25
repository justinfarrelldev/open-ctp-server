package engine

import (
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual OWN MapAnalysis producer. Complete retained outgoing source lists may
// prove that this map pass adds no piracy loss; a current route census cannot
// replace missing endpoint history. Positive route valuation remains unjoined.
func nativeSourceMapOwnPiracyLoss(state State, actor string, r *rules.RuntimeRules) (*int64, error) {
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		if errors.Is(err, ErrNativeEconomyUnavailable) {
			return nil, nil
		} // old missing city order stays UNKNOWN
		return nil, err
	}
	zero := int64(0)
	if len(cities) == 0 {
		return &zero, nil
	}
	if !nativeRouteLifecycleSelected(r) {
		return nil, nil
	}
	if err = nativeTradeHeader(state, r); err != nil {
		return nil, err
	}
	for _, id := range cities {
		at, known := nativeTradeCity(state.NativeTradeRoutes, id)
		if !known {
			return nil, ErrNativeEconomyUnavailable
		}
		row := state.NativeTradeRoutes.Cities[at]
		if row.SourceRouteIDs == nil {
			return nil, ErrNativeEconomyUnavailable
		}
		if len(row.SourceRouteIDs) != 0 {
			return nil, nil
		}
	}
	return &zero, nil
}
