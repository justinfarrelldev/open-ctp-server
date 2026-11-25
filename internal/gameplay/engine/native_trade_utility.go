package engine

import (
	"context"
	"fmt"
	"math"
)

// SourceTradeUtilityValue is tradeutil_GetTradeValue, NOT TradeRouteData.GetValue
// or a route's stored Gold. This is shared mechanical arithmetic, not an
// observer capability: policy callers MUST bind authorized destination identity/
// visibility/contact/war/embargo/risk BEFORE querying it. No raw destination
// resource distance, supply, inventory or world census is returned.
func SourceTradeUtilityValue(s State, owner, destinationID, goodID string) (int32, error) {
	actor, known := playerByIDValue(s, owner)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	dest, known := cityByID(s, destinationID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	// First cast in the source is performed by the shared retained-distance body.
	value, err := SourceResourceTradeValue(s, destinationID, goodID)
	if err != nil {
		return 0, err
	}
	boosted := math.Trunc(float64(value) * 1.05)
	// The AgreementMatrix self slot has no actual trade pact. If BOTH possible
	// foreign pact completions give the same integer, missing pact history is
	// irrelevant and must not be defaulted or unnecessarily demanded.
	if owner == dest.OwnerID || boosted == float64(value) {
		return value, nil
	}
	// AgreementMatrix::HasAgreement rejects EITHER source0 party before its
	// matrix lookup. This decisive branch needs no missing old pact baseline.
	peer, known := playerByIDValue(s, dest.OwnerID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	if actor.NativeIndex != nil && *actor.NativeIndex == 0 || peer.NativeIndex != nil && *peer.NativeIndex == 0 {
		return value, nil
	}
	if s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Pacts == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if err := validateDiplomaticProtocol(s); err != nil {
		return 0, err
	}
	if _, err := nativeProtocolParty(s, owner); err != nil {
		return 0, err
	}
	if _, err := nativeProtocolParty(s, dest.OwnerID); err != nil {
		return 0, err
	}
	if !NativeDiplomaticPactActive(s, owner, dest.OwnerID, "trade") {
		return value, nil
	}
	if math.IsNaN(boosted) || math.IsInf(boosted, 0) || boosted < 0 || boosted > math.MaxInt32 {
		return 0, fmt.Errorf("source trade-pact value overflows SINT32")
	}
	return int32(boosted), nil // Second, SEPARATE truncation after the actual pact.
}

// NativeCurrentExportQuote is own-route information only. It is not route/path/
// body authority and deliberately does not expose raw destination economy data.
type NativeCurrentExportQuote struct {
	RouteID, DestinationCityID string
	Price                      int32
}

// OwnNativeCurrentExportQuote is the CURRENT selling-price branch of source
// ManageGoodsTradeRoutes. The actual own existing export itself binds the legal
// price target (unlike NEW candidate destinations, which need visibility/etc).
// Source computes this before filtering new visible destinations. Never replace
// that branch with a foreign-city census or old route.Gold/current-map repair.
func OwnNativeCurrentExportQuote(ctx context.Context, s State, actor, cityID, goodID string) (*NativeCurrentExportQuote, error) {
	current, err := OwnNativeCurrentPolicyExport(ctx, s, actor, cityID, goodID)
	if err != nil || current == nil {
		return nil, err
	}
	price, err := SourceTradeUtilityValue(s, actor, current.DestinationCityID, goodID)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &NativeCurrentExportQuote{RouteID: current.RouteID, DestinationCityID: current.DestinationCityID, Price: price}, nil
}
