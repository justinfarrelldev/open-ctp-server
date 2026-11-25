package engine

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Happy::CalcHappiness: source positive social SUM grants a fixed +2, NOT
// the sum. Martial law precedes entertainers/buildings/wonders; crime is last.
// The explicit default-mod profile excludes arbitrary CityHappiness callbacks.
func (i *NativeEconomicInspector) happiness(ctx context.Context, city City, nation Nation, social EconomicSocialSettings, g map[string]float64, e nativeEconomicEffects, cache NativeCityEconomyState, firstPass bool) (float64, float64, NativeCityEconomyState, error) {
	if !i.runtime.PollutionDisabled && !nativePipeline(i.runtime) {
		return 0, 0, cache, fmt.Errorf("native ecology/pollution pipeline unsupported")
	}
	if cache.OwnerTransition && !firstPass {
		return 0, 0, cache, ErrNativeEconomyUnavailable
	}
	if firstPass {
		cache.OwnerTransition = false
	}
	difficulty := i.runtime.DifficultyEffects()
	if difficulty == nil {
		return 0, 0, cache, ErrNativeEconomyUnavailable
	}
	happy := float64(difficulty.BaseContentment)
	if cityHasTemporaryFullHappiness(city) {
		return 100, cache.Crime, cache, nil
	}
	if e.allContent || e.noUnhappy {
		return happy, cache.Crime, cache, nil
	}
	happy += difficulty.BigCityScale * math.Min(difficulty.BigCityOffset, 0)
	if firstPass {
		count := max(1, ownedCityCount(i.state, city.OwnerID))
		cache.TooManyCities = 0
		if float64(count) > g["TooManyCitiesThreshold"] {
			cache.TooManyCities = -g["TooManyCitiesCoefficient"] * (float64(count) - g["TooManyCitiesThreshold"])
		}
		cache.ConquestDistress -= cache.ConquestDistress * g["ConquestDistressDecay"]
		// Source distance consumes a maintained path cost, not geometric distance.
		// A genuine fresh first city/capital has known zero. Unsupported later path
		// histories cannot be reconstructed from the legacy rounded cache.
		if !nativePipeline(i.runtime) && g["EmpireDistanceScale"] != 0 && count > 1 && !hasEffect(cityEffects(i.state, city), EffectCapitol) {
			return 0, 0, cache, fmt.Errorf("native capital-path cost history unavailable")
		}
		cache.EmpireDistance = 0
		if nativePipeline(i.runtime) {
			distance, err := i.nativeEmpireDistance(city, nation, g, e)
			if err != nil {
				return 0, 0, cache, err
			}
			cache.EmpireDistance = distance
		}
		cache.Timed = 0
		for _, effect := range city.Effects {
			if effect.Kind == EffectHappiness {
				cache.Timed += float64(effect.Value)
			}
		}
	}
	happy += cache.TooManyCities + cache.ConquestDistress + cache.EmpireDistance
	if nativePipeline(i.runtime) && !i.runtime.PollutionDisabled && !e.noPollutionUnhappiness && g["PollutionUnhappyCoef"] != 0 {
		if cache.Ecology == nil {
			return 0, 0, cache, ErrNativeEconomyUnavailable
		}
		happy -= g["PollutionUnhappyCoef"] * float64(cache.Ecology.Total)
	}
	defeat := 0.0
	if i.runtime.NativeEconomy.Version == rules.NativeEconomyVersionV2 {
		if nation.NativeEconomy == nil {
			return 0, 0, cache, ErrNativeEconomyUnavailable
		}
		if err := validateNativeNationEconomy(i.state, nation, i.runtime); err != nil {
			return 0, 0, cache, err
		}
		defeat = (nation.NativeEconomy.RawHomeDefeat - nation.NativeEconomy.RawOverseasDefeat) / float64(max(1, ownedCityCount(i.state, city.OwnerID)))
	} else if nation.PeaceMovement != nil && (nation.PeaceMovement.RawHomeDefeat != 0 || nation.PeaceMovement.RawOverseasDefeat != 0) {
		return 0, 0, cache, fmt.Errorf("native fractional peace-movement history unavailable")
	}
	var overseas, war float64
	if nativePipeline(i.runtime) {
		if nation.NativeEconomy == nil || nation.NativeEconomy.Peace == nil {
			return 0, 0, cache, ErrNativeEconomyUnavailable
		}
		if err := validateNativePlayerPeace(i.state, nation); err != nil {
			return 0, 0, cache, err
		}
		overseas = nation.NativeEconomy.Peace.Overseas / float64(max(1, ownedCityCount(i.state, city.OwnerID)))
		war = nation.NativeEconomy.Peace.WarDiscontent
	} else {
		var err error
		overseas, war, err = i.ownPeaceTerms(ctx, city.OwnerID, g)
		if err != nil {
			return 0, 0, cache, err
		}
	}
	peace := defeat - overseas - war
	peace += peace * e.lowerPeace
	happy += peace
	delta := func(value int, expect, positive, negative float64) float64 {
		d := float64(value) - expect
		if d > 0 {
			return d * positive
		}
		return d * negative
	}
	work := delta(social.Workday, g["WorkdayExpectation"], g["PositiveWorkdayCoef"], g["NegativeWorkdayCoef"])
	wages := delta(social.Wages, g["WagesExpectation"], g["PositiveWagesCoef"], g["NegativeWagesCoef"])
	rations := delta(social.Rations, g["RationsExpectation"], g["PositiveRationsCoef"], g["NegativeRationsCoef"])
	if work+wages+rations > 0 {
		happy += 2
	} else {
		happy += work
		happy += wages
		happy += rations
	}
	happy += cache.Timed
	if i.runtime.NativeEconomy.PlayerHappiness != nil {
		if nation.NativeEconomy == nil || nation.NativeEconomy.PlayerHappiness == nil {
			return 0, 0, cache, ErrNativeEconomyUnavailable
		}
		if err := validateNativePlayerHappinessState(i.state, nation, i.runtime); err != nil {
			return 0, 0, cache, err
		}
		happy += float64(nation.NativeEconomy.PlayerHappiness.Modifier)
	}
	for _, effect := range nation.Effects {
		// Source player timed happiness is separate from CalcFeats below.
		// Shared feat records live in the same slice, but count only once.
		if effect.Kind == EffectHappiness && !strings.HasPrefix(effect.ID, "feat:") {
			happy += float64(effect.Value)
		}
	}
	if happy < g["MartialLawThreshold"] {
		defenders := i.martialLawDefenders(city)
		happy = math.Min(happy+float64(min(defenders, int(g["MaxMartialLawUnits"])))*g["MartialLawEffect"], g["MartialLawThreshold"])
	}
	pops := i.specialists(nation)
	happy += float64(city.Specialists["POP_ENTERTAINER"]*pops[0]) + float64(e.happiness) + e.wonderHappy + e.featHappiness
	crime := 0.0
	if happy <= g["CrimeOffset"] {
		crime = .01 * (g["CrimeOffset"] - happy)
		crime += (e.lowerCrime - e.wonderCrime/100) * crime
		crime *= g["CrimeCoef"]
		crime = math.Max(0, math.Min(1, crime))
	}
	if math.IsNaN(happy) || math.IsInf(happy, 0) || math.Abs(happy) > 1<<53 {
		return 0, 0, cache, fmt.Errorf("invalid native fractional happiness")
	}
	return happy, crime, cache, nil
}

func (i *NativeEconomicInspector) growth(city City, foodDelta float64, e nativeEconomicEffects) (int, error) {
	sizes := i.runtime.NativeEconomy.Sizes
	index := len(sizes) - 1
	for n, size := range sizes {
		if city.Population <= size.Population {
			index = n
			break
		}
	}
	size := sizes[index]
	maxGrowth, minGrowth := float64(size.GrowthRate), float64(size.MinGrowthRate)
	minimumPopulation := 0.0
	if index > 0 {
		minimumPopulation = float64(sizes[index-1].Population) + 1
	}
	overcrowding := float64(size.BaseOvercrowding + e.overcrowding)
	maximum := float64(size.BaseMaxPop + e.maxPopulation)
	base := maxGrowth
	if float64(city.Population) >= overcrowding {
		if maximum <= overcrowding {
			return 0, fmt.Errorf("native growth overcrowding denominator invalid")
		}
		ratio := (float64(city.Population) - overcrowding) / (maximum - overcrowding)
		base = (1 - ratio*ratio) * maxGrowth
	}
	if foodDelta < 0 {
		delta := math.Max(foodDelta, -float64(size.MaxSurplusFood))
		denom := float64(size.Population) - minimumPopulation
		if denom == 0 {
			return 0, fmt.Errorf("native negative growth population denominator zero")
		}
		scale := (float64(city.Population) - minimumPopulation) / denom
		rate := maxGrowth - scale*(maxGrowth-minGrowth)
		return nativeInt(delta / float64(size.MaxSurplusFood) * rate)
	}
	delta := math.Min(foodDelta, float64(size.MaxSurplusFood))
	rate, err := nativeInt(base * (delta / float64(city.Population)))
	if err != nil {
		return 0, err
	}
	rate = min(rate, i.runtime.NativeEconomy.Constants.MaxAbsoluteGrowthRate)
	if city.Population > sizes[len(sizes)-1].Population || city.Rioting {
		rate = 0
	}
	return rate, nil
}
