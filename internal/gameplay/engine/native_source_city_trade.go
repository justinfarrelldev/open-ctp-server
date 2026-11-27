package engine

import "slices"

// CityData::CalculateTradeRoutes (1715–1819) spends freshly collected local
// supply in endpoint-array order and appends dead routes in reverse order.
// Only the outgoing resource-shortage branch is handled here. The route stays
// live (including for this City's route income) until the retained tail runs.
func (s *nativeSourceResolutionSession) queueUnsupportedCityExports(city *City, ref NativeSourceCallbackReference) error {
	if !nativeRouteLifecycleSelected(s.runtime) {
		return nil
	}
	if city.NativeEconomy.SourceCollection.Callback.ParticipantInvocation != ref.ParticipantInvocation {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativeTradeHeader(*s.state, s.runtime); err != nil {
		return err
	}
	pool := s.state.NativeTradeRoutes
	row, known := nativeTradeCity(pool, city.ID)
	if !known || pool.Lifecycle == nil || pool.Cities[row].SourceRouteIDs == nil || city.NativeEconomy.Goods == nil {
		return ErrNativeEconomyUnavailable
	}
	ids := pool.Cities[row].SourceRouteIDs
	if len(ids) == 0 {
		return nil
	}
	remaining := make(map[string]int32, len(city.NativeEconomy.Goods.Resources))
	for _, good := range city.NativeEconomy.Goods.Resources {
		remaining[good.ID] = good.Collecting
	}
	var dead []NativeSourceEvent
	for _, id := range ids {
		if err := s.pollContext(); err != nil {
			return err
		}
		route, found := tradeRouteByID(s.state, id)
		if !found || route.Native == nil || route.SourceCityID != city.ID || route.Native.OwnerID != s.actor {
			return ErrNativeEconomyUnavailable
		}
		supply, known := remaining[route.GoodID]
		if !known {
			return ErrNativeEconomyUnavailable
		}
		if supply > 0 {
			remaining[route.GoodID]--
			continue
		}
		dead = append(dead, NativeSourceEvent{Kind: NativeSourceEventKillTradeRoute, Actor: s.actor, TradeRouteID: id, TradeRemovalCause: NativeRouteRemovedSender})
	}
	slices.Reverse(dead)
	return s.insertBatch(nativeSourceTail, dead)
}
