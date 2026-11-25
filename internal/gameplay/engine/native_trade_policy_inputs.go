package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeTradePolicyUnavailable(err error) bool {
	return errors.Is(err, ErrNativeEconomyUnavailable) || errors.Is(err, ErrNativeFreightUnavailable) || errors.Is(err, ErrNativeDiplomaticParticipantUnavailable) || errors.Is(err, errNativeWonderEffectUnavailable)
}

// Private numeric policy section; no events/body/IDs/RNG/frontier are executed.
// New quotes are limited to the authorized current observation set. Missing
// quotes are not actionable: omit that proposal rather than inventing a price.
func prepareNativeGoodsTradePolicy(ctx context.Context, s State, actor string, r *rules.RuntimeRules) (retail.GoodsTradeInput, bool, error) {
	var none retail.GoodsTradeInput
	if ctx == nil {
		return none, false, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return none, false, err
	}
	if r == nil || r.ContentHash != s.Rules.ContentHash {
		return none, false, ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeDiplomaticParticipants(s, r); err != nil {
		return none, false, err
	}
	local, err := OwnNativeLocalTradeGoods(ctx, s, actor)
	if nativeTradePolicyUnavailable(err) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	total, used, err := OwnNativeFreight(s, actor)
	if nativeTradePolicyUnavailable(err) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	input := retail.GoodsTradeInput{TotalFreight: total, UnusedFreight: total - used, Offers: []retail.GoodsTradeOffer{}}
	if len(local) == 0 {
		return input, true, ctx.Err()
	}
	own, known := playerByIDValue(s, actor)
	if !known || own.NativeIndex == nil {
		return none, false, ErrNativeSourceFrameUnavailable
	}
	destinations, err := nativeGovernorTradeDestinations(ctx, s, own, r)
	if nativeTradePolicyUnavailable(err) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	cancellations := []string{}
	for _, good := range local {
		if err := ctx.Err(); err != nil {
			return none, false, err
		}
		offer := retail.GoodsTradeOffer{SourceCityID: good.SourceCityID, GoodID: good.GoodID, Destinations: []retail.GoodsTradeDestination{}}
		current, err := OwnNativeCurrentExportQuote(ctx, s, actor, good.SourceCityID, good.GoodID)
		if nativeTradePolicyUnavailable(err) {
			continue // Preserve an existing export whose terms cannot be priced.
		}
		if err != nil {
			return none, false, err
		}
		if current != nil {
			offer.Current = &retail.GoodsTradeCurrent{RouteID: current.RouteID, DestinationCityID: current.DestinationCityID, Price: int64(current.Price)}
		}
		maximum := int64(0)
		for _, dest := range destinations {
			if dest == good.SourceCityID || current != nil && dest == current.DestinationCityID {
				continue
			}
			risk, err := OwnNativeTradeRoutePiracyRisk(ctx, s, actor, good.SourceCityID, dest)
			if nativeTradePolicyUnavailable(err) {
				continue // No actionable quote; do not invent a price, risk or distance.
			}
			if err != nil {
				return none, false, err
			}
			if risk {
				continue
			}
			price, err := SourceTradeUtilityValue(s, actor, dest, good.GoodID)
			if nativeTradePolicyUnavailable(err) {
				continue // No actionable quote; do not invent a price, risk or distance.
			}
			if err != nil {
				return none, false, err
			}
			// Neither source max-price/demand branch uses the cost of a
			// nonpositive quote; do not fabricate or demand that irrelevant fact.
			if price <= 0 {
				continue
			}
			cost, err := SourceTradePolicyDistance(s, good.SourceCityID, dest)
			if nativeTradePolicyUnavailable(err) {
				continue // No actionable quote; do not invent a price, risk or distance.
			}
			if err != nil {
				return none, false, err
			}
			offer.Destinations = append(offer.Destinations, retail.GoodsTradeDestination{CityID: dest, Price: int64(price), Cost: float64(cost)})
			if int64(price) > maximum && cost < total {
				maximum = int64(price)
			}
		}
		if current != nil {
			cancel := current.Price > 0 && int64(current.Price) < maximum
			if !cancel {
				risk, err := OwnNativeTradeRoutePiracyRisk(ctx, s, actor, good.SourceCityID, current.DestinationCityID)
				if nativeTradePolicyUnavailable(err) {
					continue
				}
				if err != nil {
					return none, false, err
				}
				offer.Current.PiracyRisk = &risk
				cancel = risk
			}
			if cancel {
				cancellations = append(cancellations, current.RouteID)
			}
		}
		input.Offers = append(input.Offers, offer)
	}
	if len(cancellations) > 0 {
		facts, err := OwnNativeTradeCancellationEffects(ctx, s, actor, cancellations)
		if nativeTradePolicyUnavailable(err) {
			return none, false, nil
		}
		if err != nil {
			return none, false, err
		}
		effects := map[string]*retail.GoodsTradeFreightEffect{}
		for _, fact := range facts {
			effects[fact.RouteID] = &retail.GoodsTradeFreightEffect{FreightReleased: fact.FreightReleased, TraderFreightLost: fact.TraderFreightLost}
		}
		for i := range input.Offers {
			current := input.Offers[i].Current
			if current == nil {
				continue
			}
			if effect, needed := effects[current.RouteID]; needed {
				current.CancelEffect = effect
			}
		}
		if len(facts) != len(cancellations) {
			return none, false, fmt.Errorf("source cancellation section incomplete")
		}
	}
	if err := ctx.Err(); err != nil {
		return none, false, err
	}
	return input, true, nil
}

// ManageGoodsTradeRoutes visits source player slots in order and uses
// UnitData::GetVisibility (Direct|Temporary without cheat toggles). Sticky
// source city visibility does not grant live quotes: intersect it with the
// actor's current gameplay sight before considering any foreign city pair.
func nativeGovernorTradeDestinations(ctx context.Context, s State, actor Player, r *rules.RuntimeRules) ([]string, error) {
	cohort, err := nativeDiplomaticParticipantCohort(s, r)
	if err != nil {
		return nil, err
	}
	sight := MovementSight(s, actor.ID, true)
	actorBit := uint32(1) << uint(*actor.NativeIndex)
	observed := make(map[string][]string)
	for i := range s.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		city := &s.Cities[i]
		// Only inspect city identities and source visibility at observed sites.
		// Do not query another actor's physical city array or consult fog memory.
		if !sight[city.TileID] || city.OwnerID == actor.ID || city.NativeEconomy == nil {
			continue
		}
		vision := city.NativeEconomy.Vision
		if vision != nil && vision.Version == nativeUnitVisionVersion && (vision.Direct|vision.Temporary)&actorBit != 0 {
			observed[city.OwnerID] = append(observed[city.OwnerID], city.ID)
		}
	}
	var destinations []string
	for _, receiver := range cohort {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if *receiver.NativeIndex == 0 { // Source traversal starts at 1.
			continue
		}
		if receiver.ID == actor.ID {
			// Native ordinary city birth/ownership establishes own visibility.
			own, err := SourceActorCityRoster(s, actor.ID)
			if err != nil {
				return nil, err
			}
			destinations = append(destinations, own...)
			continue
		}
		cities := observed[receiver.ID]
		if len(cities) == 0 || playersAtWar(s, actor.ID, receiver.ID) {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, s, actor.ID, receiver.ID, r)
		if err != nil {
			return nil, err
		}
		if !contact {
			continue
		}
		if s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Directions == nil {
			return nil, ErrNativeDiplomaticParticipantUnavailable
		}
		if nativeDiplomaticEmbargo(s, receiver.ID, actor.ID) {
			continue
		}
		// Never recover foreign physical roster order; ties within this slot
		// use a stable order of already observed identities.
		sort.Strings(cities)
		destinations = append(destinations, cities...)
	}
	return destinations, ctx.Err()
}
