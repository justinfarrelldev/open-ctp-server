package engine

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only current OWN ordinary-mechanics effects leave these kernels. Neither
// foreign technology nor wonder inventories are projected to an AI observer.
// Snapshot/rounded Wonder.Effects are not source database coefficients.
func nativeSourceWonderRegardValue(ctx context.Context, state State, actor string, runtime *rules.RuntimeRules) (int64, error) {
	assets, err := nativeSourceOwnedActiveWonders(ctx, state, actor, runtime)
	if err != nil {
		return 0, err
	}
	var amount int64
	for _, asset := range assets {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		fields, err := asset.Fields()
		if err != nil {
			return 0, err
		}
		found := false
		for _, field := range fields {
			if field.Key != "IncreaseRegard" {
				continue
			}
			if found || len(field.Values) != 1 || len(field.Fields) != 0 {
				return 0, fmt.Errorf("invalid source IncreaseRegard field")
			}
			found = true
			value, err := strconv.ParseInt(field.Values[0], 10, 32)
			if err != nil {
				return 0, fmt.Errorf("invalid source IncreaseRegard sint32: %w", err)
			}
			amount += value
			if amount < math.MinInt32 || amount > math.MaxInt32 {
				return 0, fmt.Errorf("source IncreaseRegard sum overflows sint32")
			}
		}
	}
	return amount, nil
}

// Static source rows are returned read-only in source DB order. This is the
// common ownership/global-obsolescence/pin frontier for scalar and Bit getters.
func nativeSourceOwnedActiveWonders(ctx context.Context, state State, actor string, runtime *rules.RuntimeRules) ([]rules.NativeEconomyAsset, error) {
	if ctx == nil {
		return nil, errNativeWonderEffectUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, known := playerByIDValue(state, actor); !known {
		return nil, errNativeWonderEffectUnavailable
	}
	owned := map[string]bool{}
	for _, wonder := range state.Wonders {
		if wonder.OwnerID != actor || wonder.Destroyed {
			continue
		}
		if owned[wonder.ID] {
			return nil, fmt.Errorf("duplicate owned source wonder")
		}
		owned[wonder.ID] = true
	}
	assets := []rules.NativeEconomyAsset{}
	if len(owned) == 0 {
		return assets, nil
	}
	if runtime == nil || runtime.NativeEconomy == nil || (runtime.NativeEconomy.Version != rules.NativeEconomyVersion && runtime.NativeEconomy.Version != rules.NativeEconomyVersionV2) {
		return nil, errNativeWonderEffectUnavailable
	}
	// Avoid original FOREACH_WNDR's width-sized shift, and reject a database that
	// cannot be represented by its64-bit built-wonder mask (AI104).
	if len(runtime.NativeEconomy.Wonders) > 64 {
		return nil, fmt.Errorf("source wonder bitset exceeds64 rows")
	}
	for _, asset := range runtime.NativeEconomy.Wonders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !owned[asset.ID] {
			continue
		}
		delete(owned, asset.ID)
		obsolete, err := nativeSourceWonderObsolete(state, asset.ObsoleteBy)
		if err != nil {
			return nil, err
		}
		if !obsolete {
			assets = append(assets, asset)
		}
	}
	if len(owned) != 0 {
		return nil, errNativeWonderEffectUnavailable
	}
	return assets, nil
}
