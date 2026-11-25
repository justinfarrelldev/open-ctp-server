package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func setWarState(state *State, a, b string, atWar bool) {
	if err := setWarStateContext(context.Background(), state, a, b, atWar); err != nil {
		noteNativePhysicalMutation(state, err)
	}
}

// The basic native trade profile has ordinary immediate callbacks but no source
// event manager. Its actual war cohort must be removed through the same native
// bodies, NEVER a display-only slice filter. Source-event profiles require their
// owning queued BreakOffTrade handler (not minted from a serialized frontier).
func setWarStateContext(ctx context.Context, state *State, a, b string, atWar bool) error {
	if ctx == nil || state == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if state.NativeTradeRoutes == nil {
		setWarStateInTrial(state, a, b, atWar, false)
		return state.NativePhysicalOrderError
	}
	r, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if !nativeRouteLifecycleSelected(r) {
		setWarStateInTrial(state, a, b, atWar, false)
		return state.NativePhysicalOrderError
	}
	if err := validateNativeTradePool(*state, r); err != nil {
		return err
	}
	if err := validateNativeRouteLifecycle(*state, r); err != nil {
		return err
	}
	cohort := []string{}
	if atWar && !playersAtWar(*state, a, b) {
		// TradePool::BreakOffTrade ORIGINAL global route-array order. Snapshot IDs
		// BEFORE any immediate removal (AI116), not a forward shrinking-array loop.
		for _, id := range state.NativeTradeRoutes.Lifecycle.RouteIDs {
			if err := ctx.Err(); err != nil {
				return err
			}
			route, known := tradeRouteByID(state, id)
			if !known {
				return ErrNativeEconomyUnavailable
			}
			source, sourceKnown := cityByID(*state, route.SourceCityID)
			destination, destKnown := cityByID(*state, route.DestinationCityID)
			if !sourceKnown || !destKnown {
				return ErrNativeEconomyUnavailable
			}
			if source.OwnerID == a && destination.OwnerID == b || source.OwnerID == b && destination.OwnerID == a {
				cohort = append(cohort, id)
			}
		}
	}
	if len(cohort) > 0 && r.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if len(cohort) == 0 {
		setWarStateInTrial(state, a, b, atWar, true)
		return state.NativePhysicalOrderError
	}
	trial := cloneStateForNormalization(*state)
	copyAIObservationTrace(&trial, *state)
	setWarStateInTrial(&trial, a, b, atWar, true)
	if trial.NativePhysicalOrderError != nil {
		return trial.NativePhysicalOrderError
	}
	for _, id := range cohort {
		// BreakOffTrade223 explicitly uses SENDER_KILLED, not the unused WAR enum.
		if err := removeNativeResourceRouteContext(ctx, &trial, id, NativeRouteRemovedSender, r); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*state = trial
	return nil
}
