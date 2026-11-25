package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// SourceOwnedCityAnalysisValue reads CityData::GetValue for an actual owned
// city, including retained shields/trade, not a new collection or forecast.
// A Map callback must retain this value before later city callbacks. This
// factual reader supplies no callback, factory, work or command authority.
func SourceOwnedCityAnalysisValue(ctx context.Context, state State, actor, cityID string, r *rules.RuntimeRules) (int64, error) {
	if ctx == nil {
		return 0, fmt.Errorf("source city value requires context")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	city, ok := cityByID(state, cityID)
	if !ok || city.OwnerID != actor || city.NativeEconomy == nil || r == nil || r.NativeEconomy == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if err := validateNativeCityEconomy(state, *city, r); err != nil {
		return 0, err
	}
	mask, err := nativeSourceEffectiveBuildingMask(ctx, state, actor, cityID, r)
	if err != nil {
		return 0, err
	}
	var value int64
	// GetEffectiveBuildings does NOT filter obsolete buildings. Do not reuse
	// economic effects: obsolete buildings lose effects, not this asset value.
	for index, asset := range r.NativeEconomy.Buildings {
		if mask&(uint64(1)<<uint(index)) != 0 {
			value += int64(asset.Cost)
		}
	}
	for _, w := range state.Wonders {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if w.OwnerID != actor || w.CityID != cityID || w.Destroyed {
			continue
		}
		found := false
		for _, asset := range r.NativeEconomy.Wonders {
			if asset.ID != w.ID {
				continue
			}
			found = true
			obsolete, err := nativeSourceWonderObsolete(state, asset.ObsoleteBy)
			if err != nil {
				return 0, err
			}
			if !obsolete {
				value += int64(asset.Cost)
			}
			break
		}
		if !found {
			return 0, ErrNativeEconomyUnavailable
		}
	}
	cache := city.NativeEconomy
	value += int64(cache.NetProduction) + int64(cache.NetGold) + int64(cache.RouteGold)
	// CTP-VALUE-001: source signed32 additions may overflow before returning.
	if value < math.MinInt32 || value > math.MaxInt32 {
		return 0, fmt.Errorf("source city value exceeds SINT32")
	}
	return value, ctx.Err()
}
