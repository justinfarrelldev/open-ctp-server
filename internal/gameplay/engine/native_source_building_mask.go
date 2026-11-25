package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Corrected CityData::GetEffectiveBuildings5717: actual built OR owner ACTIVE
// wonder grants (AI119 excludes the stale/uncounted original grant cache), NOT
// cityEffects' obsolete-filtered economic effect list. The pinned complete
// NativeEconomy asset ARRAY retains source DB order; canonical ID sort is not a
// bit index. This numeric getter grants no sale or source callback authority.
func nativeSourceEffectiveBuildingMask(ctx context.Context, state State, actor, cityID string, runtime *rules.RuntimeRules) (uint64, error) {
	if ctx == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if !nativePipeline(runtime) || len(runtime.NativeEconomy.Buildings) > 64 {
		return 0, ErrNativeEconomyUnavailable
	}
	city, known := cityByID(state, cityID)
	if !known || city.OwnerID != actor || city.NativeEconomy == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if err := validateNativeCityEconomy(state, *city, runtime); err != nil {
		return 0, err
	}
	effective := map[string]bool{}
	for _, building := range city.Buildings {
		if effective[building.ID] {
			return 0, fmt.Errorf("duplicate actual source building")
		}
		effective[building.ID] = true
	}
	wonders, err := nativeSourceOwnedActiveWonders(ctx, state, actor, runtime)
	if err != nil {
		return 0, err
	}
	for _, wonder := range wonders {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		fields, err := wonder.Fields()
		if err != nil {
			return 0, err
		}
		seen := false
		for _, field := range fields {
			if field.Key != "BuildingEverywhere" {
				continue
			}
			if seen || len(field.Values) != 1 || len(field.Fields) != 0 {
				return 0, fmt.Errorf("invalid source wonder building grant")
			}
			seen = true
			effective[field.Values[0]] = true
		}
	}
	var mask uint64
	for index, asset := range runtime.NativeEconomy.Buildings {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if effective[asset.ID] {
			mask |= uint64(1) << uint(index)
			delete(effective, asset.ID)
		}
	}
	if len(effective) != 0 {
		return 0, fmt.Errorf("actual/effective building absent from pinned source DB")
	}
	return mask, nil
}
