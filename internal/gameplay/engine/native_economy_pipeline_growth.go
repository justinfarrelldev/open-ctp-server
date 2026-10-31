package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func advanceNativePipelinePopulation(ctx context.Context, state *State, city *City, runtime *rules.RuntimeRules, result *NativeCityEconomicResult, e nativeEconomicEffects) error {
	partial := int64(city.NativeEconomy.PartialPopulation)
	if result.FoodDelta < 0 && result.GrowthRate < 0 {
		if city.StarvationTurns > 0 {
			city.StarvationTurns--
			return nil
		}
		partial -= 10000
	}
	partial += int64(result.GrowthRate)
	if result.FoodDelta >= 0 {
		city.StarvationTurns = runtime.NativeEconomy.PipelineConstants.BaseStarvationProtection + e.starvationProtection
	}
	previous := city.Population
	if partial >= 10000 {
		if city.Population == math.MaxInt32 {
			return fmt.Errorf("native population overflow")
		}
		city.Population++
		partial -= 10000
	} else if result.FoodDelta < 0 && partial < 0 {
		city.Population--
		partial += 10000
		trimNativePopulationSpecialists(city)
	}
	if partial < math.MinInt32 || partial > math.MaxInt32 {
		return fmt.Errorf("native source population debt overflow")
	}
	city.NativeEconomy.PartialPopulation = int(partial)
	if city.Population != previous {
		recordAICityPopulation(state, *city, previous)
	}
	if city.Population <= 0 {
		if nativeWorldEcologyEnabled(runtime) {
			return DestroyNativeCity(ctx, state, city.ID)
		}
		removeCityByID(state, city.ID)
	}
	return nil
}

// Source ChangePopulation removes normal workers first, then source enum order;
// slave reservation is conserved until a real physical population loss needs it.
func trimNativePopulationSpecialists(city *City) {
	total := 0
	for _, count := range city.Specialists {
		total += count
	}
	excess := max(0, total-city.Population)
	if excess == 0 {
		return
	}
	city.Specialists = cloneIntMap(city.Specialists)
	for _, kind := range []string{"POP_SCIENTIST", "POP_ENTERTAINER", "POP_FARMER", "POP_LABORER", "POP_MERCHANT", "POP_SLAVE"} {
		remove := min(excess, city.Specialists[kind])
		city.Specialists[kind] -= remove
		excess -= remove
		if city.Specialists[kind] == 0 {
			delete(city.Specialists, kind)
		}
	}
}
