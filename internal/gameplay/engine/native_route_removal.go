package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// All supported paid-route removals run Player::RemoveTradeRoute's first-trader
// Kill. NO_INITIAL_CARAVANS is not a public free-removal escape: creation checks
// capacity in its owned trial before publishing any pool object.
type NativeRouteRemovalCause string

const (
	NativeRouteRemovedSender       NativeRouteRemovalCause = "sender-killed"
	NativeRouteRemovedRecipient    NativeRouteRemovalCause = "recipient-killed"
	NativeRouteRemovedWar          NativeRouteRemovalCause = "war"
	NativeRouteRemovedEmbargo      NativeRouteRemovalCause = "embargo"
	NativeRouteRemovedCity         NativeRouteRemovalCause = "city-removed"
	NativeRouteRemovedRetarget     NativeRouteRemovalCause = "changed-destination"
	NativeRouteRemovedOwnerChanged NativeRouteRemovalCause = "city-changed-owner"
)

func removeNativeResourceRouteContext(ctx context.Context, state *State, id string, cause NativeRouteRemovalCause, rt *rules.RuntimeRules) error {
	if ctx == nil || state == nil || state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !nativeRouteLifecycleSelected(rt) {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativeRouteLifecycle(*state, rt); err != nil {
		return err
	}
	next, err := canonicalClone(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	if err := removeNativeResourceRouteInTrial(ctx, &next, id, cause, rt); err != nil {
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

// AI-099: the original live-city/re-serialization destructor branch advances
// a forward index while Kill shrinks the arrays. Capture real source order and
// remove backwards; ordinary source pool deletion has a different validity path.
func removeNativeCityTradeRoutesInTrial(ctx context.Context, state *State, cityID string, cause NativeRouteRemovalCause, rt *rules.RuntimeRules) error {
	if !nativeRouteLifecycleSelected(rt) {
		return nil
	}
	n, known := nativeTradeCity(state.NativeTradeRoutes, cityID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	row := state.NativeTradeRoutes.Cities[n]
	endpoints := [][]string{append([]string(nil), row.SourceRouteIDs...), append([]string(nil), row.DestinationRouteIDs...)}
	if cause == NativeRouteRemovedOwnerChanged {
		// CityData::ResetCityOwner3622–3629: incoming BEFORE outgoing, reverse
		// within each actual endpoint list. Destruction has a different order.
		endpoints[0], endpoints[1] = endpoints[1], endpoints[0]
	}
	for _, ids := range endpoints {
		for index := len(ids) - 1; index >= 0; index-- {
			if _, present := tradeRouteByID(state, ids[index]); !present {
				continue
			}
			if err := removeNativeResourceRouteInTrial(ctx, state, ids[index], cause, rt); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeNativeTradeCityAtDeath(state *State, cityID string) error {
	if state.NativeTradeRoutes == nil || state.NativeTradeRoutes.Lifecycle == nil {
		return nil
	}
	n, known := nativeTradeCity(state.NativeTradeRoutes, cityID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	row := state.NativeTradeRoutes.Cities[n]
	if len(row.SourceRouteIDs) != 0 || len(row.DestinationRouteIDs) != 0 {
		return fmt.Errorf("native city deletion precedes route callbacks")
	}
	state.NativeTradeRoutes.Cities = append(state.NativeTradeRoutes.Cities[:n], state.NativeTradeRoutes.Cities[n+1:]...)
	return nil
}

func deleteNativeRouteReference(ids []string, id string) ([]string, error) {
	for n, value := range ids {
		if value == id {
			return append(ids[:n], ids[n+1:]...), nil
		}
	}
	return nil, fmt.Errorf("native route removal missing actual reference")
}

// Only an already-owned resolution trial calls this while endpoint/cell/payer
// callbacks are in flight. No intermediate canonical validation/second queue.
func removeNativeResourceRouteInTrial(ctx context.Context, state *State, id string, cause NativeRouteRemovalCause, rt *rules.RuntimeRules) error {
	if ctx == nil || state == nil || state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	switch cause {
	case NativeRouteRemovedSender, NativeRouteRemovedRecipient, NativeRouteRemovedWar, NativeRouteRemovedEmbargo, NativeRouteRemovedCity, NativeRouteRemovedRetarget, NativeRouteRemovedOwnerChanged:
	default:
		return fmt.Errorf("unsupported native route removal cause")
	}
	route, known := tradeRouteByID(state, id)
	if !known || route.Native == nil {
		return fmt.Errorf("native route absent")
	}
	data := cloneNativeResourceRoute(route.Native)
	source, known := cityByID(*state, route.SourceCityID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	dest, known := cityByID(*state, route.DestinationCityID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	si, known := nativeTradeCity(state.NativeTradeRoutes, source.ID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	di, known := nativeTradeCity(state.NativeTradeRoutes, dest.ID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	var err error
	state.NativeTradeRoutes.Cities[si].SourceRouteIDs, err = deleteNativeRouteReference(state.NativeTradeRoutes.Cities[si].SourceRouteIDs, id)
	if err != nil {
		return err
	}
	state.NativeTradeRoutes.Cities[di].DestinationRouteIDs, err = deleteNativeRouteReference(state.NativeTradeRoutes.Cities[di].DestinationRouteIDs, id)
	if err != nil {
		return err
	}
	decrement := func(city *City, selling bool) error {
		if city.NativeEconomy == nil || city.NativeEconomy.Goods == nil {
			return ErrNativeEconomyUnavailable
		}
		for n, row := range city.NativeEconomy.Goods.Resources {
			if row.ID != route.GoodID {
				continue
			}
			value := &city.NativeEconomy.Goods.Resources[n].Buying
			if selling {
				value = &city.NativeEconomy.Goods.Resources[n].Selling
			}
			if *value <= 0 {
				return fmt.Errorf("native resource counter underflow")
			}
			*value--
			return nil
		}
		return fmt.Errorf("native route resource outside endpoint DB")
	}
	if err := decrement(source, true); err != nil {
		return err
	}
	if err := decrement(dest, false); err != nil {
		return err
	}
	ai, known := nativeTraderActor(state.NativeTradeRoutes, data.PayingForID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	actor := &state.NativeTradeRoutes.Actors[ai]
	if route.TransportCost < 1 || int64(actor.UsedTransportPoints) < int64(route.TransportCost) {
		return fmt.Errorf("native route used freight underflow")
	}
	actor.UsedTransportPoints -= int32(route.TransportCost)
	// Player::KillATrader is exactly the FIRST actual trader, not one per cost
	// point. Its guarded empty-array branch does not manufacture a replacement.
	if len(actor.UnitIDs) > 0 {
		free, err := nativeFreeTradeRoutes(*state, data.PayingForID, rt)
		if err != nil {
			return err
		}
		if !free {
			first := actor.UnitIDs[0]
			if err := killNativeUnitInTrial(ctx, state, first, NativeUnitDeathUnknown, "", rt); err != nil {
				return err
			}
		}
	}
	cells, err := prepareNativeCellObjects(state, rt)
	if err != nil {
		return err
	}
	for _, tile := range data.Path {
		if err := cells.mutatePoolObject(ctx, tile, NativeCellObjectTradeRoute, id, false); err != nil {
			return err
		}
	}
	state.NativeTradeRoutes.Lifecycle.RouteIDs, err = deleteNativeRouteReference(state.NativeTradeRoutes.Lifecycle.RouteIDs, id)
	if err != nil {
		return err
	}
	for n, r := range state.TradeRoutes {
		if r.ID == id {
			state.TradeRoutes = append(state.TradeRoutes[:n], state.TradeRoutes[n+1:]...)
			return ctx.Err()
		}
	}
	return fmt.Errorf("native route pool removal missing object")
}
