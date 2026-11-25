package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeTradePolicyUnavailable(err error) bool {
	return errors.Is(err, ErrNativeEconomyUnavailable) || errors.Is(err, ErrNativeFreightUnavailable) || errors.Is(err, ErrNativeDiplomaticParticipantUnavailable) || errors.Is(err, errNativeWonderEffectUnavailable)
}

// Private numeric policy section; no events/body/IDs/RNG/frontier are executed.
// Uncontacted/war/embargoed public players need NO foreign city inventory scan.
// Until the source-visibility/observed-destination cohort joins, an otherwise
// eligible foreign player leaves the WHOLE section unavailable, not empty.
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
	cohort, err := nativeDiplomaticParticipantCohort(s)
	if err != nil {
		return none, false, err
	}
	for _, other := range cohort {
		if err := ctx.Err(); err != nil {
			return none, false, err
		}
		if other.ID == actor || other.NativeIndex == nil || *other.NativeIndex == 0 {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, s, actor, other.ID, r)
		if nativeTradePolicyUnavailable(err) {
			return none, false, nil
		}
		if err != nil {
			return none, false, err
		}
		if !contact || playersAtWar(s, actor, other.ID) {
			continue
		}
		if s.DiplomaticProtocol == nil {
			return none, false, nil
		}
		if nativeDiplomaticEmbargo(s, other.ID, actor) {
			continue
		}
		return none, false, nil // No hidden foreign city/owner/current-visibility census.
	}
	cities, err := SourceActorCityRoster(s, actor)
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
			return none, false, nil
		}
		if err != nil {
			return none, false, err
		}
		if current != nil {
			offer.Current = &retail.GoodsTradeCurrent{RouteID: current.RouteID, DestinationCityID: current.DestinationCityID, Price: int64(current.Price)}
		}
		maximum := int64(0)
		if *own.NativeIndex > 0 { // Source opponent traversal starts1; self0 is excluded.
			// Native ordinary city birth/ownership sets its owner's visibility. This
			// proof is not extended to foreign cities or inferred from current sight.
			for _, dest := range cities {
				if dest == good.SourceCityID || current != nil && dest == current.DestinationCityID {
					continue
				}
				risk, err := OwnNativeTradeRoutePiracyRisk(ctx, s, actor, good.SourceCityID, dest)
				if nativeTradePolicyUnavailable(err) {
					return none, false, nil
				}
				if err != nil {
					return none, false, err
				}
				if risk {
					continue
				}
				price, err := SourceTradeUtilityValue(s, actor, dest, good.GoodID)
				if nativeTradePolicyUnavailable(err) {
					return none, false, nil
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
					return none, false, nil
				}
				if err != nil {
					return none, false, err
				}
				offer.Destinations = append(offer.Destinations, retail.GoodsTradeDestination{CityID: dest, Price: int64(price), Cost: float64(cost)})
				if int64(price) > maximum && cost < total {
					maximum = int64(price)
				}
			}
		}
		if current != nil {
			cancel := current.Price > 0 && int64(current.Price) < maximum
			if !cancel {
				risk, err := OwnNativeTradeRoutePiracyRisk(ctx, s, actor, good.SourceCityID, current.DestinationCityID)
				if nativeTradePolicyUnavailable(err) {
					return none, false, nil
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
