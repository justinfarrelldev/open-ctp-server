package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type nativeSupportResult struct{ Trade, WageDebit, UpkeepDebit, UnpaidWages int }

// Actual DoSupport only. Readonly candidates NEVER call this, debit a wallet,
// sell a building, or clamp their unpaid signed budget deficit. AI-068 clears
// the already settled wage gap so building support cannot charge it twice.
func applyNativePipelineSupport(state *State, city *City, runtime *rules.RuntimeRules, gross, wages, upkeep int) (nativeSupportResult, error) {
	result := nativeSupportResult{Trade: gross - wages}
	nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
	if nation == nil {
		return result, ErrNativeEconomyUnavailable
	}
	if result.Trade < 0 {
		gap := -result.Trade
		result.WageDebit = min(gap, nation.Gold)
		result.UnpaidWages = gap - result.WageDebit
		nation.Gold -= result.WageDebit
		result.Trade = 0
	}
	result.Trade -= upkeep
	if result.Trade >= 0 {
		return result, nil
	}
	for -int64(result.Trade) > int64(nation.Gold) {
		cheapest := -1
		bestUpkeep := math.MaxInt32
		for n, asset := range runtime.NativeEconomy.Buildings {
			if asset.Upkeep <= 0 || asset.Upkeep >= bestUpkeep {
				continue
			}
			for _, built := range city.Buildings {
				if built.ID == asset.ID {
					cheapest = n
					bestUpkeep = asset.Upkeep
					break
				}
			}
		}
		if cheapest < 0 {
			break
		}
		asset := runtime.NativeEconomy.Buildings[cheapest]
		value, err := nativeInt(float64(asset.Cost) * runtime.NativeEconomy.PipelineConstants.BuildingProductionToValueModifier)
		if err != nil {
			return result, err
		}
		if int64(result.Trade)+int64(value) > math.MaxInt32 {
			return result, fmt.Errorf("native building sale trade overflow")
		}
		result.Trade += value
		if err := recordNativeGaiaBuildingChange(state, city, asset.ID, -1, runtime); err != nil {
			return result, err
		}
		removeBuildingByID(city, asset.ID)
		queue := city.Queue[:0]
		for _, item := range city.Queue {
			if requireProductionUnlock(*state, *city, item, runtime) == nil {
				queue = append(queue, item)
			}
		}
		city.Queue = queue
		discardRushIfFrontRemoved(city)
	}
	// Source unconditionally discards a sale's positive surplus at the end of
	// this shortage branch. Preserve forfeiture, exclude unrelated wallet wipe
	// and negative debit (AI-068); only actual remaining deficit spends savings.
	if result.Trade < 0 {
		result.UpkeepDebit = min(-result.Trade, nation.Gold)
		nation.Gold -= result.UpkeepDebit
	}
	result.Trade = 0
	return result, nil
}
