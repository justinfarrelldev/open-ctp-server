package engine

import (
	"context"
	"fmt"
)

// NativeLocalTradeGood is only an own source-policy input, not a route/body
// authorization. HasResource is collecting>selling; imports are irrelevant.
type NativeLocalTradeGood struct {
	SourceCityID       string
	GoodID             string
	HasUnexportedLocal bool
}

// OwnNativeLocalTradeGoods binds IsLocalResource/HasResource to actual retained
// owned supply. Never recollects a city's current radius, reads foreign supply,
// sorts a city census or infers missing counters from display City.Goods.
func OwnNativeLocalTradeGoods(ctx context.Context, s State, actor string) ([]NativeLocalTradeGood, error) {
	if ctx == nil {
		return nil, fmt.Errorf("source local goods require context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cities, err := SourceActorCityRoster(s, actor)
	if err != nil {
		return nil, err
	}
	rows := []NativeLocalTradeGood{}
	if len(cities) == 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return rows, nil
	} // Actual physical array proves no city loop.
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	if r == nil || r.NativeGoods == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	for _, id := range cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		city, known := cityByID(s, id)
		if !known || city.OwnerID != actor || city.NativeEconomy == nil || city.NativeEconomy.Goods == nil {
			return nil, ErrNativeEconomyUnavailable
		}
		if err := validateNativeCityEconomyIdentity(s, *city, r); err != nil {
			return nil, err
		}
		if err := validateNativeCityGoods(city.NativeEconomy.Goods, r); err != nil {
			return nil, err
		}
		for _, supply := range city.NativeEconomy.Goods.Resources {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if supply.Collecting > 0 {
				rows = append(rows, NativeLocalTradeGood{SourceCityID: city.ID, GoodID: supply.ID, HasUnexportedLocal: supply.Collecting > supply.Selling})
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

// NativePolicyExport contains own route identities, not pricing/path/body
// authority. Selling price must be FRESH tradeutil_GetTradeValue, not route.Gold.
type NativePolicyExport struct{ RouteID, DestinationCityID string }

// OwnNativeCurrentPolicyExport mirrors the conditional GetResourceTradeRoute
// read in ManageGoodsTradeRoutes: an available local copy does NOT select an
// existing export, even if another copy of the same good is already sold.
func OwnNativeCurrentPolicyExport(ctx context.Context, s State, actor, cityID, goodID string) (*NativePolicyExport, error) {
	if ctx == nil {
		return nil, fmt.Errorf("current export requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, known := playerByIDValue(s, actor); !known {
		return nil, ErrNativeEconomyUnavailable
	}
	city, known := cityByID(s, cityID)
	if !known || city.OwnerID != actor || city.NativeEconomy == nil || city.NativeEconomy.Goods == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	if r == nil || r.NativeGoods == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := validateNativeCityEconomyIdentity(s, *city, r); err != nil {
		return nil, err
	}
	if err := validateNativeCityGoods(city.NativeEconomy.Goods, r); err != nil {
		return nil, err
	}
	var supply *NativeCityGoodSupply
	for i := range city.NativeEconomy.Goods.Resources {
		row := &city.NativeEconomy.Goods.Resources[i]
		if row.ID == goodID {
			supply = row
			break
		}
	}
	if supply == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if supply.Collecting == 0 || supply.Collecting > supply.Selling {
		return nil, ctx.Err()
	}
	if !nativeRouteLifecycleSelected(r) || s.NativeTradeRoutes == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := validateNativeTradePool(s, r); err != nil {
		return nil, err
	}
	index, known := nativeTradeCity(s.NativeTradeRoutes, city.ID)
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	for _, id := range s.NativeTradeRoutes.Cities[index].SourceRouteIDs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		route, known := tradeRouteByID(&s, id)
		if !known || route.Native == nil || route.SourceCityID != city.ID || route.Native.OwnerID != actor {
			return nil, ErrNativeEconomyUnavailable
		}
		if route.GoodID == goodID {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return &NativePolicyExport{RouteID: route.ID, DestinationCityID: route.DestinationCityID}, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, nil
}
