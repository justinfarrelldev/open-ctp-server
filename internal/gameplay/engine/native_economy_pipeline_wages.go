package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// AI-067: source's post-city affordability loop accumulates the previous
// candidate's requirement and omits legal-2. Recompute each candidate, bounded
// by the five ordinary levels; automatic mechanics are controller-neutral.
func normalizeNativePipelineWages(state *State, runtime *rules.RuntimeRules, actors ...string) error {
	actor := ""
	if len(actors) > 0 {
		actor = actors[0]
	}
	if !nativePipeline(runtime) {
		return nil
	}
	var inspector *NativeEconomicInspector
	for n := range state.Nations {
		nation := &state.Nations[n]
		if actor != "" && nation.ID != nationForPlayer(*state, actor) {
			continue
		}
		if nation.Wages == nil {
			continue
		}
		old := *nation.Wages
		level := old
		for level > -2 {
			per := int(float64(level)*runtime.NativeEconomy.Constants.UnitWages + runtime.NativeEconomy.Constants.BaseWages)
			required := int64(0)
			for _, city := range state.Cities {
				if nationForPlayer(*state, city.OwnerID) == nation.ID {
					required += int64(per) * int64(city.Population-city.Specialists["POP_SLAVE"])
				}
			}
			if required > math.MaxInt32 {
				return fmt.Errorf("native wage requirement overflow")
			}
			if required <= int64(nation.Gold) {
				break
			}
			level--
		}
		if level == old {
			continue
		}
		value := level
		nation.Wages = &value
		if inspector == nil {
			var err error
			inspector, err = newNativeEconomicInspector(*state, runtime, nil)
			if err != nil {
				return err
			}
			if actor == "" {
				inspector.state.Phase.Turn = nativeActualIncomeYear(*state)
			}
		}
		for index := range state.Cities {
			city := &state.Cities[index]
			if nationForPlayer(*state, city.OwnerID) != nation.ID || city.NativeEconomy == nil {
				continue
			}
			g := map[string]float64(nil)
			for _, gov := range runtime.NativeEconomy.Governments {
				if gov.ID == nation.GovernmentID {
					g = gov.Values
					break
				}
			}
			if g == nil {
				return ErrNativeEconomyUnavailable
			}
			effects, err := inspector.cityEffects(*city, *nation)
			if err != nil {
				return err
			}
			social := EconomicSocialSettings{Workday: *nation.Workday, Wages: level, Rations: *nation.Rations}
			happy, crime, cache, err := inspector.happiness(context.Background(), *city, *nation, social, g, effects, *city.NativeEconomy, false)
			if err != nil {
				return err
			}
			cache.Happiness = happy
			cache.Crime = crime
			city.NativeEconomy = cloneNativeCityEconomy(&cache)
			city.Happiness = int(happy)
			city.CrimePercent = int(crime * 100)
		}
	}
	return nil
}
