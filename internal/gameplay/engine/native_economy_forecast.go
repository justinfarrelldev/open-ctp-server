package engine

import (
	"context"
	"fmt"
	"math"
)

// OwnNativeEconomicForecast is a separately versioned canonical owner producer.
// Its native source metrics never borrow shared integer Yield/happiness. The
// transport must authenticate actor/game/policy and exact current revision.
func (i *Inspector) OwnNativeEconomicForecast(ctx context.Context, request OwnEconomicForecastRequest) (*OwnEconomicForecast, error) {
	if ctx == nil {
		return nil, fmt.Errorf("native forecast requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i == nil || i.runtime == nil || i.runtime.NativeEconomy == nil {
		return nil, nil
	}
	if request.Version != NativeEconomicForecastVersion || request.PlayerID == "" || request.Revision != i.state.Revision || request.Turn != i.state.Phase.Turn || request.RulesHash != i.state.Rules.ContentHash {
		return nil, fmt.Errorf("native economic identity/revision/pin mismatch")
	}
	if request.Specialists != nil && request.CityID == "" {
		return nil, fmt.Errorf("native absolute population requires owned city")
	}
	if request.CityID != "" {
		n, known := i.cities[request.CityID]
		if !known || i.state.Cities[n].OwnerID != request.PlayerID {
			return nil, fmt.Errorf("native economic city unavailable")
		}
	}
	nation := nationForID(&i.state, nationForPlayer(i.state, request.PlayerID))
	if nation == nil || nation.Workday == nil || nation.Wages == nil || nation.Rations == nil {
		return nil, nil
	}
	prepared, err := i.preparedNativeEconomy(ctx)
	if err != nil {
		return nil, err
	}
	social := EconomicSocialSettings{Workday: *nation.Workday, Wages: *nation.Wages, Rations: *nation.Rations}
	if request.Social != nil {
		social = *request.Social
	}
	out := &OwnEconomicForecast{Request: request, Social: social, Treasury: nation.Gold, FranchiseProduction: nation.FranchiseProduction}
	if nativePipeline(i.runtime) {
		out.SourceSliderMoney = &NativeSourceSliderMoney{Version: NativeSourceSliderMoneyVersion, WholeEmpire: request.CityID == "", Treasury: nation.Gold, Cities: []NativeSourceCityMoney{}}
	}
	out.Request.Specialists = cloneIntMap(request.Specialists)
	if request.Social != nil {
		value := *request.Social
		out.Request.Social = &value
	}
	if nativeMaterialEnabled(i.runtime) {
		ledger, _, _, err := nativeMaterialForActor(i.state, request.PlayerID)
		if err != nil {
			return nil, err
		}
		out.ReadinessCost, err = nativeReadinessIntegerCost(ledger.Cost, false)
		if err != nil {
			return nil, err
		}
	} else {
		out.ReadinessCost = readinessSupportCost(i.state, *nation, map[string]bool{request.PlayerID: true}, i.runtime)
	}
	for _, city := range i.state.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID != request.PlayerID || request.CityID != "" && request.CityID != city.ID {
			continue
		}
		result, err := prepared.City(ctx, city.ID, request.PlayerID, request.Specialists, request.Social)
		if err != nil {
			return nil, err
		}
		if result == nil {
			return nil, nil
		}
		if !result.ProductionKnown {
			out.SourceSliderMoney = nil
		}
		if out.SourceSliderMoney != nil {
			out.SourceSliderMoney.Cities = append(out.SourceSliderMoney.Cities, NativeSourceCityMoney{ID: city.ID, GrossGold: result.GrossGold, NetGoldBeforeExplicitCosts: int64(result.NetGold) + int64(result.Wages) + int64(result.Upkeep), Wages: result.Wages, Upkeep: result.Upkeep})
		}
		counts := city.Specialists
		if request.Specialists != nil {
			counts = request.Specialists
		}
		f := func(value float64) *float64 { return &value }
		metrics := NativeCityEconomicMetrics{GrowthRate: f(float64(result.GrowthRate)), GrossGold: f(float64(result.GrossGold))}
		if result.ProductionKnown {
			metrics.Value = f(float64(result.Value))
			metrics.GrossProduction = f(float64(result.GrossProduction))
		}
		var bounds *NativePopulationForecast
		if result.HappinessKnown {
			metrics.Happiness = f(result.Happiness)
			bounds, err = prepared.populationBounds(ctx, city, counts, social, result.Happiness)
			if err != nil {
				return nil, err
			}
		}
		out.Cities = append(out.Cities, OwnEconomicCityForecast{ID: city.ID, Population: city.Population, Specialists: cloneIntMap(counts), NativeMetrics: metrics, NativePopulation: bounds, ProducedFood: result.ProducedFood, NetFood: int(result.FoodDelta), GrossProduction: result.GrossProduction, NetProduction: result.NetProduction, GrossGold: result.GrossGold, NetGold: result.NetGold, WagesNeeded: result.Wages, BuildingUpkeep: result.Upkeep, Happiness: int(result.Happiness)})
	}
	// Even exact native city trade is not a forecast of all authorized empire
	// receipts (foreign conversion, piracy, wonder transfers and upkeep). Do not
	// repeat shared-v1's pretax-cash certification bug here.
	return out, nil
}

func (i *Inspector) preparedNativeEconomy(ctx context.Context) (*NativeEconomicInspector, error) {
	i.nativeEconomyMu.Lock()
	if i.nativeEconomy != nil {
		prepared := i.nativeEconomy
		i.nativeEconomyMu.Unlock()
		return prepared, nil
	}
	i.nativeEconomyMu.Unlock()
	prepared, err := newNativeEconomicInspectorContext(ctx, i.state, i.runtime, i.coordinates)
	if err != nil {
		return nil, err
	}
	// Context implementations are callbacks too: never hold our mutex through
	// Err, and never publish a cancelled or only partly prepared snapshot.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	i.nativeEconomyMu.Lock()
	if i.nativeEconomy == nil {
		i.nativeEconomy = prepared
	} else {
		prepared = i.nativeEconomy
	}
	i.nativeEconomyMu.Unlock()
	return prepared, nil
}

// OwnNativeCityMetrics are CURRENT source getters from actual ordinary callback
// state, not a fresh next-candidate forecast. Cached crime changes after a real
// callback, so reprocessing resources would incorrectly replace current growth
// or trade with a future probe. Value alone adds current effective asset costs.
func (i *Inspector) OwnNativeCityMetrics(ctx context.Context, cityID, actor string) (*NativeCityEconomicMetrics, error) {
	if ctx == nil {
		return nil, fmt.Errorf("native current metrics require context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i == nil || i.runtime == nil || i.runtime.NativeEconomy == nil {
		return nil, nil
	}
	n, known := i.cities[cityID]
	if !known || i.state.Cities[n].OwnerID != actor {
		return nil, nil
	}
	city := i.state.Cities[n]
	cache := city.NativeEconomy
	if cache == nil || !cache.Evaluated {
		return nil, nil
	}
	if err := validateNativeCityEconomy(i.state, city, i.runtime); err != nil {
		return nil, err
	}
	prepared, err := i.preparedNativeEconomy(ctx)
	if err != nil {
		return nil, err
	}
	nation := nationForID(&i.state, nationForPlayer(i.state, actor))
	if nation == nil {
		return nil, nil
	}
	effects, err := prepared.cityEffects(city, *nation)
	if err != nil {
		return nil, err
	}
	f := func(v float64) *float64 { return &v }
	metrics := &NativeCityEconomicMetrics{GrossGold: f(float64(cache.GrossGold)), GrowthRate: f(float64(cache.GrowthRate)), Happiness: f(cache.Happiness)}
	if !nativeCityInfectionEnabled(i.runtime) || cache.ProductionKnown {
		value, err := nativeInt(float64(effects.value + city.Yields.Production + cache.NetGold + cache.RouteGold))
		if err != nil {
			return nil, err
		}
		metrics.Value = f(float64(value))
		metrics.GrossProduction = f(float64(cache.GrossProduction))
	}
	return metrics, ctx.Err()
}

func (i *NativeEconomicInspector) populationBounds(ctx context.Context, city City, counts map[string]int, social EconomicSocialSettings, happiness float64) (*NativePopulationForecast, error) {
	nation := nationForID(&i.state, nationForPlayer(i.state, city.OwnerID))
	if nation == nil {
		return nil, nil
	}
	profile := i.runtime.NativeEconomy
	index := nativeSizeIndex(profile, city.Population)
	out := &NativePopulationForecast{MaximumWorkers: int64(min(city.Population, profile.Sizes[index].MaxWorkers))}
	known := map[string]bool{"": true}
	for _, advance := range nation.Advances {
		known[advance] = true
	}
	values := [5]int{}
	indices := [5]int{-1, -1, -1, -1, -1}
	for n, pop := range profile.Pops {
		if !known[pop.EnableAdvance] {
			continue
		}
		for kind, value := range [5]int{pop.Happiness, pop.Food, pop.Production, pop.Commerce, pop.Science} {
			if value > 0 && value > values[kind] {
				values[kind] = value
				indices[kind] = n
			}
		}
	}
	for n, index := range indices {
		out.Available[n] = index > 0
	}
	if indices[0] >= 0 {
		bound := func(threshold int) int64 {
			delta := float64(threshold-int(happiness)) / float64(values[0])
			if delta < 0 {
				delta = math.Floor(delta)
			} else {
				delta = math.Ceil(delta)
			}
			return max(0, int64(counts["POP_ENTERTAINER"])+int64(delta))
		}
		out.EntertainerMinimum = bound(profile.Constants.RiotLevel)
		out.EntertainerMaximum = bound(profile.Constants.VeryHappyThreshold)
	}
	required := float64(city.Population-counts["POP_SLAVE"]) * (float64(social.Rations)*profile.Constants.UnitRations + profile.Constants.BaseRations)
	workers, feasible, err := i.minimumFoodWorkers(ctx, city, required)
	if err != nil {
		return nil, err
	}
	// The shared corrected assignment reserves slaves separately (AI-014).
	out.MinimumWorkers = max(0, workers-int64(counts["POP_SLAVE"]))
	out.FoodWorkersFeasible = feasible
	return out, nil
}

// Governor::ComputeMinimumFoodWorkers uses STRICT < full radius, unlike resource
// collection's <=. Preserve that difference and first radius/population break;
// AI-014 rejects empty/zero-food/infeasible denominators rather than NaN citizens.
func (i *NativeEconomicInspector) minimumFoodWorkers(ctx context.Context, city City, required float64) (int64, bool, error) {
	if required <= 0 {
		return 0, true, nil
	}
	center, known := i.centers[city.ID]
	if !known {
		return 0, false, ErrNativeEconomyUnavailable
	}
	sizes := i.runtime.NativeEconomy.Sizes
	for n, size := range sizes {
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		fullRadius := 0
		if n > 0 {
			fullRadius = sizes[n-1].SquaredRadius
		}
		fullFood, partFood := int64(0), int64(0)
		seen := map[string]bool{}
		for dy := -size.IntRadius; dy <= size.IntRadius; dy++ {
			for dx := -size.IntRadius; dx <= size.IntRadius; dx++ {
				point, valid := i.state.coordinate(center.X+dx, center.Y+dy)
				if !valid {
					continue
				}
				tile, ok := i.tileAt(point)
				if !ok || seen[tile.ID] || tile.InfluenceCityID != city.ID {
					continue
				}
				seen[tile.ID] = true
				output, err := i.cellYield(tile, tile.ID == city.TileID)
				if err != nil {
					return 0, false, err
				}
				x, y := i.state.TileDelta(center, tile)
				if x*x+y*y < fullRadius {
					fullFood += int64(output.Food)
				} else {
					partFood += int64(output.Food)
				}
			}
		}
		if float64(fullFood+partFood) > required || size.Population > city.Population || n == len(sizes)-1 {
			base := 0
			if n > 0 && fullRadius > 0 {
				base = sizes[n-1].MaxWorkers
			}
			maximum := min(city.Population, size.MaxWorkers)
			if partFood <= 0 {
				if float64(fullFood) >= required {
					return int64(min(base, maximum)), base <= maximum, nil
				}
				return int64(maximum), false, nil
			}
			utilization := (required - float64(fullFood)) / float64(partFood)
			workers := int64(base) + int64(math.Ceil(utilization*float64(size.MaxWorkers-base)))
			return max(0, min(int64(maximum), workers)), utilization <= 1 && workers <= int64(maximum), nil
		}
	}
	return 0, false, nil
}
