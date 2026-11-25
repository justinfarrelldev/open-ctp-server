package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type nativePiracyPolicy struct {
	memory func() (int64, bool, error)
	cost   func(string) (int64, bool, error)
}

// Ordinary shared-world computation, not callback authority. The caller owns row
// privately. Missing a late source fact invalidates ALL its prepared effects;
// only the typed dispatcher can stamp and publish a completed callback.
func computeNativePiracyRoutes(ctx context.Context, state State, row *NativeDiplomaticParticipant, round int32, runtime *rules.RuntimeRules, policy nativePiracyPolicy) (bool, error) {
	if ctx == nil || row == nil || row.Piracy == nil || runtime == nil || policy.memory == nil || policy.cost == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	memory := int64(0)
	if len(row.Piracy.Events) > 0 {
		value, known, err := policy.memory()
		if err != nil || !known {
			return false, err
		}
		memory = value
	}
	accumulator, err := prepareNativePiracyAccumulator(ctx, row.Piracy.Events, round, memory)
	if err != nil {
		return false, err
	}
	ids, err := SourceActorCityRoster(state, row.PlayerID)
	if err != nil {
		if errors.Is(err, ErrNativeEconomyUnavailable) {
			return false, nil
		}
		return false, err
	}
	if len(ids) > 0 && !nativeRouteLifecycleSelected(runtime) {
		return false, nil
	}
	if nativeRouteLifecycleSelected(runtime) {
		if err := nativeTradeHeader(state, runtime); err != nil {
			return false, err
		}
	}
	ordered := []string{}
	wanted := map[string]string{}
	for _, cityID := range ids {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		city, known := cityByID(state, cityID)
		if !known || city.OwnerID != row.PlayerID {
			return false, ErrNativeEconomyUnavailable
		}
		at, known := nativeTradeCity(state.NativeTradeRoutes, cityID)
		if !known {
			return false, ErrNativeEconomyUnavailable
		}
		for _, id := range state.NativeTradeRoutes.Cities[at].SourceRouteIDs {
			if _, duplicate := wanted[id]; duplicate {
				return false, fmt.Errorf("duplicate source piracy route")
			}
			wanted[id] = cityID
			ordered = append(ordered, id)
		}
	}
	routes := map[string]TradeRoute{}
	for _, route := range state.TradeRoutes {
		if _, own := wanted[route.ID]; own {
			routes[route.ID] = route
		}
	}
	visible := MovementSight(state, row.PlayerID, false)
	for _, id := range ordered {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		route, known := routes[id]
		if !known || route.SourceCityID != wanted[id] || route.Native == nil || route.Native.Version != rules.NativeTradeLifecycleVersion || route.Native.OwnerID != row.PlayerID {
			return false, ErrNativeEconomyUnavailable
		}
		if route.PiratingArmyID == "" {
			continue
		}
		if _, valid := armyByID(&state, route.PiratingArmyID); !valid {
			continue
		}
		pirate, err := observedNativePirateOwner(ctx, state, row.PlayerID, route.PiratingArmyID, visible)
		if err != nil {
			return false, err
		}
		if pirate == "" {
			return false, nil
		}
		if diplomacy.ParticipantPeerFor(&row.Core, pirate) == nil {
			return false, ErrNativeDiplomaticParticipantUnavailable
		}
		cost, known, err := policy.cost(pirate)
		if err != nil || !known {
			return false, err
		}
		row.Core, err = diplomacy.LogParticipantRegard(ctx, row.Core, pirate, diplomacy.RegardGold, int64(round), cost, 0, "REGARD_EVENT_PER_ROUTE_PIRACY")
		if err != nil {
			return false, err
		}
		if err := accumulator.record(nativePiracyKey{route.SourceCityID, route.DestinationCityID, pirate}, round); err != nil {
			return false, err
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	row.Piracy.Events = accumulator.events()
	return true, nil
}
