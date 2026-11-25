package retail

import (
	"context"
	"fmt"
	"math"
	"sort"
)

// These are explicitly known, already-authorized section inputs. Producers
// must retain own city/good order and public eligible destination order; missing
// live quotes/history cannot be represented as empty lists or zero quantities.
// This numeric plan is NEVER an ordinary body or source-event authority seal.
type GoodsTradeDestination struct {
	CityID string
	Price  int64
	// SINT32 tradeutil_GetTradeDistance result, stored as source double cost.
	// This is NOT the accurate A* ordinary route transport cost.
	Cost float64
}
type GoodsTradeCurrent struct {
	RouteID, DestinationCityID string
	Price                      int64
	// Nil is unknown, not no piracy. A decisive price improvement can avoid
	// this source OR branch entirely.
	PiracyRisk *bool
	// Nil is unknown, not zero adjustment; required ONLY for a cancellation.
	CancelEffect *GoodsTradeFreightEffect
}
type GoodsTradeFreightEffect struct {
	// Actual owning-actor used points released; zero for another payer or
	// when DontAdjustPoints suppresses it.
	FreightReleased int32
	// Actual owning-actor FIRST trader capacity lost by source cancellation,
	// not the route cost or an invented refund. Multiple cancellations require
	// the genuine successive source trader order from the owning producer.
	TraderFreightLost int32
}
type GoodsTradeOffer struct {
	SourceCityID, GoodID string
	Current              *GoodsTradeCurrent
	Destinations         []GoodsTradeDestination
}
type GoodsTradeInput struct {
	TotalFreight, UnusedFreight int32
	Offers                      []GoodsTradeOffer
}
type GoodsTradeSend struct {
	SourceCityID, DestinationCityID, GoodID string
	Price                                   int64
	Cost                                    float64
}
type GoodsTradePlan struct {
	NeededFreight, UnusedFreight float64
	Cancel                       []string
	Send                         []GoodsTradeSend
}

func PlanGoodsTrade(ctx context.Context, in GoodsTradeInput) (GoodsTradePlan, error) {
	var none GoodsTradePlan
	if err := scheduleContext(ctx); err != nil {
		return none, err
	}
	finite := func(v float64) bool {
		return !math.IsNaN(v) && !math.IsInf(v, 0)
	}
	if in.TotalFreight < 0 || in.UnusedFreight > in.TotalFreight {
		return none, fmt.Errorf("invalid known freight section")
	}
	result := GoodsTradePlan{UnusedFreight: float64(in.UnusedFreight), Cancel: []string{}, Send: []GoodsTradeSend{}}
	candidates := []GoodsTradeSend{}
	tuples := map[[2]string]bool{}
	cancelled := map[string]bool{}
	for _, offer := range in.Offers {
		if err := ctx.Err(); err != nil {
			return none, err
		}
		key := [2]string{offer.SourceCityID, offer.GoodID}
		if key[0] == "" || key[1] == "" || tuples[key] {
			return none, fmt.Errorf("invalid/duplicate source good")
		}
		tuples[key] = true
		selling := int64(-1)
		if c := offer.Current; c != nil {
			if c.RouteID == "" || c.DestinationCityID == "" || c.DestinationCityID == offer.SourceCityID || c.Price < 0 || c.Price > math.MaxInt32 {
				return none, fmt.Errorf("invalid actual current route/cancellation facts")
			}
			selling = c.Price
		}
		bestPrice, maxPrice := int64(0), int64(0)
		bestCost, maxCost := 0.0, 0.0
		maxCity := ""
		destinations := map[string]bool{}
		for _, quote := range offer.Destinations {
			if err := ctx.Err(); err != nil {
				return none, err
			}
			if quote.CityID == "" || quote.CityID == offer.SourceCityID || destinations[quote.CityID] {
				return none, fmt.Errorf("invalid authorized destination")
			}
			destinations[quote.CityID] = true
			if offer.Current != nil && quote.CityID == offer.Current.DestinationCityID {
				continue
			}
			if quote.Price < math.MinInt32 || quote.Price > math.MaxInt32 || !finite(quote.Cost) || quote.Cost < 1 || quote.Cost > math.MaxInt32 || quote.Cost != math.Trunc(quote.Cost) {
				return none, fmt.Errorf("invalid authorized trade quote")
			}
			if quote.Price > bestPrice {
				bestPrice, bestCost = quote.Price, quote.Cost
			}
			if quote.Price > maxPrice && quote.Cost < float64(in.TotalFreight) {
				maxPrice, maxCost, maxCity = quote.Price, quote.Cost, quote.CityID
			}
		}
		result.NeededFreight += bestCost
		if !finite(result.NeededFreight) {
			return none, fmt.Errorf("source freight demand overflow")
		}
		cancelCurrent := false
		if c := offer.Current; c != nil {
			cancelCurrent = selling > 0 && selling < maxPrice
			if !cancelCurrent {
				if c.PiracyRisk == nil {
					return none, fmt.Errorf("current route piracy risk unavailable")
				}
				cancelCurrent = *c.PiracyRisk
			}
		}
		if c := offer.Current; c != nil && cancelCurrent {
			if c.CancelEffect == nil {
				return none, fmt.Errorf("actual cancellation freight effects unavailable")
			}
			effect := *c.CancelEffect
			if effect.FreightReleased < 0 || effect.TraderFreightLost < 0 {
				return none, fmt.Errorf("invalid actual cancellation freight effects")
			}
			if cancelled[c.RouteID] {
				return none, fmt.Errorf("source route cancellation repeated")
			}
			cancelled[c.RouteID] = true
			result.Cancel = append(result.Cancel, c.RouteID)
			// AI111: KillTradeRoute ALSO kills the first actual trader. Preserve
			// actual released used points but subtract real lost capacity.
			result.UnusedFreight += float64(effect.FreightReleased) - float64(effect.TraderFreightLost)
			if !finite(result.UnusedFreight) {
				return none, fmt.Errorf("post-cancellation freight overflow")
			}
		}
		if maxPrice > 0 && (selling < 0 || selling < maxPrice) {
			candidates = append(candidates, GoodsTradeSend{SourceCityID: offer.SourceCityID, DestinationCityID: maxCity, GoodID: offer.GoodID, Price: maxPrice, Cost: maxCost})
		}
	}
	result.NeededFreight -= float64(in.TotalFreight)
	if !finite(result.NeededFreight) {
		return none, fmt.Errorf("net source freight demand overflow")
	}
	// AI110: the original ascending value/descending cost comparator funds worse
	// routes first. Correct to higher value/lower cost; retain source ties stably.
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Price != candidates[j].Price {
			return candidates[i].Price > candidates[j].Price
		}
		return candidates[i].Cost < candidates[j].Cost
	})
	for _, route := range candidates {
		if err := ctx.Err(); err != nil {
			return none, err
		}
		if result.UnusedFreight <= 0 {
			break
		}
		if route.Cost < result.UnusedFreight {
			result.Send = append(result.Send, route)
			result.UnusedFreight -= route.Cost
		}
	}
	if err := ctx.Err(); err != nil {
		return none, err
	}
	return result, nil
}
