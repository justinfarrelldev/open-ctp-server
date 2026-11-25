package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func invalidateNativeCityTurnHistory(city *City) {
	if city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return
	}
	city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
	city.NativeEconomy.TurnState = nil
}
func invalidateNativeCityWonderQueueHistory(city *City, before, after []ProductionItem) {
	for _, queue := range [][]ProductionItem{before, after} {
		for _, item := range queue {
			if item.Kind == ProductionWonder {
				invalidateNativeCityTurnHistory(city)
				return
			}
		}
	}
}

// Player::EndTurn visits the actual source city roster before units. This
// bounded branch proves CityData's deferred sale/buy and BuildQueue's wonder
// messages inactive from constructor/writer history, not from queue emptiness.
func endNativeSourceCities(session *nativeSourceResolutionSession, ref NativeSourceCallbackReference) error {
	ctx, s, r := session.ctx, session.state, session.runtime
	if !session.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s, ref, NativeSourceCallbackPlayerEnd, ref.Actor); err != nil {
		return err
	}
	if ctx == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ids, err := SourceActorCityRoster(*s, ref.Actor)
	if err != nil {
		return err
	}
	if len(ids) > 0 && !sourceProductionQueuePolicy(r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	events := []NativeSourceEvent{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		city, ok := cityByID(*s, id)
		if !ok || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativeCityEconomy(*s, *city, r); err != nil {
			return err
		}
		p := city.NativeEconomy.TurnState
		if p.PendingAIRush != nil {
			return ErrNativeSourceFrameUnavailable
		}
		if p.PendingSaleIndex != -1 || p.WonderStarted != 0 || p.WonderStopped != 0 || p.WonderComplete != 0 || p.BuyFrontEventSerial != 0 {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		// CityData::EndTurn2242 and BuildQueue::EndTurn333. No actual child event
		// or wonder tracker/message branch was skipped; active variants stay open.
		city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
		p = city.NativeEconomy.TurnState
		p.WonderStarted, p.WonderStopped, p.SettlerPending = 0, 0, false
		p.LastEnd = copyMapValue(&ref)
		if p.BuyFront {
			if city.PaidRush == nil || city.PaidRush.Version != rules.NativeSourceRushBuyVersion {
				return ErrNativeSourceFrameUnavailable
			}
			p.BuyFront = false
			p.BuyFrontEventSerial = s.NativeSourceTurn.Events.NextSerial + uint64(len(events))
			events = append(events, NativeSourceEvent{Kind: NativeSourceEventBuyFront, Actor: ref.Actor, SubjectID: city.ID})
		} else if city.PaidRush != nil {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if err := session.insertBatch(nativeSourceTail, events); err != nil {
		return err
	}
	return ctx.Err()
}
