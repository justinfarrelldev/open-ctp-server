package engine

import (
	"errors"
	"fmt"
	"math"
)

// Actual currently processing typed event ONLY. Numerical plans, old outcomes,
// caller payloads and a completed Begin callback never grant this authority.
func (s *nativeSourceResolutionSession) runTradeEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	frontier := s.state.NativeSourceTurn.Events
	event := frontier.Current
	if event == nil || event.Actor != s.actor || frontier.SelectedActor != s.actor || frontier.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	callback := NativeSourceCallbackKind("")
	switch event.Kind {
	case NativeSourceEventKillTradeRoute:
		callback = NativeSourceCallbackKillTradeRoute
	case NativeSourceEventSendGood:
		callback = NativeSourceCallbackSendGood
	default:
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, callback)
	if err != nil {
		return err
	}
	if s.state.NativeSourceTurn.Generation == math.MaxUint64 || frontier.Consumed == math.MaxUint64 {
		return fmt.Errorf("source trade event completion exhausted")
	}
	if !nativeRouteLifecycleSelected(s.runtime) || s.state.NativeTradeRoutes == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativeTradePool(*s.state, s.runtime); err != nil {
		return err
	}
	if err := validateNativeRouteLifecycle(*s.state, s.runtime); err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	state := trial.state
	result := NativeTradeEventOutcome{Version: nativeTradeEventOutcomeVersion, PlayerID: s.actor, SourceCityID: event.TradeSourceCityID, DestinationCityID: event.TradeDestinationCityID, GoodID: event.TradeGoodID, Callback: ref}
	switch event.Kind {
	case NativeSourceEventKillTradeRoute:
		result.RouteID = event.TradeRouteID
		result.RemovalCause = event.TradeRemovalCause
		route, known := tradeRouteByID(state, event.TradeRouteID)
		if !known {
			result.Status, result.Reason = "skipped", "route_absent"
			break
		}
		if route.Native == nil {
			return ErrNativeEconomyUnavailable
		}
		result.PlayerID, result.RouteID = route.Native.PayingForID, route.ID
		result.SourceCityID, result.DestinationCityID, result.GoodID = route.SourceCityID, route.DestinationCityID, route.GoodID
		if err := removeNativeResourceRouteContext(s.ctx, state, route.ID, event.TradeRemovalCause, s.runtime); err != nil {
			return err
		}
		result.Status = "removed"
	case NativeSourceEventSendGood:
		source, sourceKnown := cityByID(*state, event.TradeSourceCityID)
		_, destKnown := cityByID(*state, event.TradeDestinationCityID)
		if !sourceKnown || !destKnown {
			result.Status, result.Reason = "skipped", "city_absent"
			break
		}
		// PlayerEvent.cpp554 uses the CURRENT actual source-city owner and payer.
		// This is mechanical argument resolution, NOT a controller/actor relabel or
		// permission to choose another country's source city at planning time.
		result.PlayerID = source.OwnerID
		current, err := OwnNativeCurrentPolicyExport(s.ctx, *state, source.OwnerID, source.ID, event.TradeGoodID)
		if err != nil {
			return err
		}
		if current != nil {
			// Player::CreateTradeRoute3302/CityData::BreakOneSourceRoute4884 queues
			// CHANGED_DESTINATION for FIRST matching source route, then retries at TAIL.
			retry := NativeSourceEvent{Kind: NativeSourceEventSendGood, Actor: event.Actor, TradeSourceCityID: event.TradeSourceCityID, TradeDestinationCityID: event.TradeDestinationCityID, TradeGoodID: event.TradeGoodID}
			kill := NativeSourceEvent{Kind: NativeSourceEventKillTradeRoute, Actor: event.Actor, TradeRouteID: current.RouteID, TradeRemovalCause: NativeRouteRemovedRetarget}
			if err := trial.insertBatch(nativeSourceTail, []NativeSourceEvent{kill, retry}); err != nil {
				return err
			}
			result.Status, result.Reason, result.RouteID = "retargeted", "retarget", current.RouteID
			break
		}
		// A zero/non-local supply is rejected by the SAME ordinary shared body,
		// excluding original Player.cpp3300's phantom-resource fallthrough (AI114).
		next := state.NativeTradeRoutes.NextRouteSequence
		err = createNativeResourceRouteContext(s.ctx, state, source.OwnerID, CreateNativeTradeRoutePayload{SourceCityID: source.ID, DestinationCityID: event.TradeDestinationCityID, GoodID: event.TradeGoodID}, s.runtime)
		if err != nil {
			var rejected *nativeTradeBodyRejection
			if !errors.As(err, &rejected) {
				return err
			}
			result.Status, result.Reason = "rejected", rejected.code
			break
		}
		id, err := nativeRouteIdentity(next)
		if err != nil {
			return err
		}
		if _, known := tradeRouteByID(state, id); !known {
			return fmt.Errorf("source SendGood returned without actual created route")
		}
		result.Status, result.RouteID = "created", id
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	if len(state.NativeTradeRoutes.EventOutcomes) >= maxNativeTradeEventOutcomes {
		state.NativeTradeRoutes.EventOutcomes = append([]NativeTradeEventOutcome{}, state.NativeTradeRoutes.EventOutcomes[len(state.NativeTradeRoutes.EventOutcomes)-maxNativeTradeEventOutcomes+1:]...)
	}
	state.NativeTradeRoutes.EventOutcomes = append(state.NativeTradeRoutes.EventOutcomes, result)
	if err := validateNativeTradeEventOutcomes(*state, s.runtime); err != nil {
		return err
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	*s.state = *state
	return nil
}
