package engine

import (
	"context"
	"fmt"
)

// NativeTradeCancellationEffect is an owning player's current freight budget
// effect, not a receipt, reservation wallet or authority to execute a body.
type NativeTradeCancellationEffect struct {
	RouteID           string
	FreightReleased   int32
	TraderFreightLost int32
}

// OwnNativeTradeCancellationEffects reads successive FIRST trader losses for
// source-ordered SENDER_KILLED intents WITHOUT running deaths/material/pollution,
// allocating IDs, drawing RNG or consuming events. Actual tail handlers must
// revalidate their then-current pool, not execute this numeric result as a seal.
// Only the selected native resource lifecycle is supported: its genuine route
// writer always creates ordinary adjusting routes; no old/GOLD/DontAdjustPoints
// route is inferred from a missing compartment or source-city heuristic.
func OwnNativeTradeCancellationEffects(ctx context.Context, s State, actor string, ids []string) ([]NativeTradeCancellationEffect, error) {
	if ctx == nil {
		return nil, fmt.Errorf("cancellation facts require context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, known := playerByIDValue(s, actor); !known {
		return nil, ErrNativeEconomyUnavailable
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	if !nativeRouteLifecycleSelected(r) || s.NativeTradeRoutes == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := validateNativeTradePool(s, r); err != nil {
		return nil, err
	}
	index, known := nativeTraderActor(s.NativeTradeRoutes, actor)
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	traders := s.NativeTradeRoutes.Actors[index].UnitIDs
	nextTrader := 0
	seen := map[string]bool{}
	out := make([]NativeTradeCancellationEffect, 0, len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if id == "" || seen[id] {
			return nil, fmt.Errorf("invalid/duplicate planned cancellation")
		}
		seen[id] = true
		route, known := tradeRouteByID(&s, id)
		if !known || route.Native == nil || route.Native.OwnerID != actor {
			return nil, ErrNativeEconomyUnavailable
		}
		effect := NativeTradeCancellationEffect{RouteID: id}
		if route.Native.PayingForID == actor {
			effect.FreightReleased = int32(route.TransportCost) // Validated source SINT32.
			if nextTrader < len(traders) {
				free, err := nativeFreeTradeRoutes(s, actor, r)
				if err != nil {
					return nil, err
				}
				if !free {
					unit, known := unitByID(s, traders[nextTrader])
					if !known {
						return nil, ErrNativeEconomyUnavailable
					}
					fact, err := nativeTraderFact(*unit, r)
					if err != nil {
						return nil, err
					}
					effect.TraderFreightLost = fact.TransportPoints
					nextTrader++
				}
			}
		}
		out = append(out, effect)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
