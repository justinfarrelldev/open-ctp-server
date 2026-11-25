package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This is an actual shared-mechanics forecast, NOT a native numeric-parity
// certificate. Source numeric mechanics require the separate explicit native
// profile/API; never relabel this shared-v1 producer as a native certificate.
const SharedEconomicForecastVersion = "ctp-shared-own-economic-forecast-v1"

type EconomicSocialSettings struct {
	Workday int `json:"workday"`
	Wages   int `json:"wages"`
	Rations int `json:"rations"`
}

type OwnEconomicForecastRequest struct {
	Version   string                  `json:"version"`
	PlayerID  string                  `json:"player_id"`
	Revision  int64                   `json:"revision"`
	Turn      int                     `json:"turn"`
	RulesHash string                  `json:"rules_hash"`
	Social    *EconomicSocialSettings `json:"social,omitempty"`
	// Empty CityID forecasts all current own cities. A nonempty CityID limits
	// disclosure to that owned city; nil Specialists means its current assignment.
	CityID      string         `json:"city_id,omitempty"`
	Specialists map[string]int `json:"specialists,omitempty"`
}

// NativeCityEconomicMetrics are separate source GetValue/GetGrowthRate/etc
// facts. Nil is unavailable, NEVER zero or a synonym for shared Yield. The
// shared-v1 producer cannot certify any of these native numerical pipelines.
type NativeCityEconomicMetrics struct {
	Value           *float64 `json:"value"`
	GrossProduction *float64 `json:"gross_production"`
	GrowthRate      *float64 `json:"growth_rate"`
	GrossGold       *float64 `json:"gross_gold"`
	Happiness       *float64 `json:"happiness"`
}

type NativePopulationForecast struct {
	MinimumWorkers      int64   `json:"minimum_workers"`
	MaximumWorkers      int64   `json:"maximum_workers"`
	FoodWorkersFeasible bool    `json:"food_workers_feasible"`
	EntertainerMinimum  int64   `json:"entertainer_minimum"`
	EntertainerMaximum  int64   `json:"entertainer_maximum"`
	Available           [5]bool `json:"available"`
}

type OwnEconomicCityForecast struct {
	NativePopulation *NativePopulationForecast `json:"native_population,omitempty"`
	NativeMetrics    NativeCityEconomicMetrics `json:"native_metrics"`
	ID               string                    `json:"id"`
	Population       int                       `json:"population"`
	Specialists      map[string]int            `json:"specialists,omitempty"`
	ProducedFood     int                       `json:"produced_food"`
	NetFood          int                       `json:"net_food"`
	GrossProduction  int                       `json:"gross_production"`
	NetProduction    int                       `json:"net_production"`
	GrossGold        int                       `json:"gross_gold"`
	// NetGold excludes the explicit WagesNeeded/BuildingUpkeep costs, but retains
	// signed post-crime shortfall before ordinary execution's zero-gold clamp.
	NetGold        int `json:"net_gold"`
	WagesNeeded    int `json:"wages_needed"`
	BuildingUpkeep int `json:"building_upkeep"`
	Happiness      int `json:"happiness"`
}

type OwnEconomicForecast struct {
	SourceSliderMoney *NativeSourceSliderMoney `json:"source_slider_money,omitempty"`
	// False means cash is unavailable, not zero. Shared-v1 city probes omit
	// authoritative science/conversion/difficulty/other-income bookkeeping.
	// Independently known specialist/resource metrics remain usable.
	CashAvailable       bool                       `json:"cash_available"`
	Request             OwnEconomicForecastRequest `json:"request"`
	Social              EconomicSocialSettings     `json:"social"`
	Cities              []OwnEconomicCityForecast  `json:"cities"`
	Treasury            int                        `json:"treasury"`
	FranchiseProduction int                        `json:"franchise_production"`
	ReadinessCost       int                        `json:"readiness_cost"`
}

type economicYield struct {
	yield                                                             Yield
	collectedGoods                                                    []string
	franchiseOwnerID                                                  string
	franchiseLoss, grossProduction, grossGold, netGold, wages, upkeep int
}

// conservedPopulation counts actual terrain workers, including reserved slaves.
// The existing shared city center is free; WorkedTileIDs consume these workers.
// Neither a slave creation/removal nor integer wrapping can reassign citizens.
func conservedPopulation(city City, specialists map[string]int) (int, error) {
	if city.Population < 1 || city.Population > math.MaxInt32 || specialists["POP_SLAVE"] != city.Specialists["POP_SLAVE"] {
		return 0, fmt.Errorf("population/slave assignment is unavailable")
	}
	total, nonworkers := 0, 0
	for kind, count := range specialists {
		if !supportedSpecialist(kind) || count < 0 || count > city.Population-total {
			return 0, fmt.Errorf("specialist assignment exceeds population")
		}
		total += count
		if kind != "POP_SLAVE" {
			nonworkers += count
		}
	}
	return city.Population - nonworkers, nil
}

// OwnEconomicForecast is a canonical-side owner-only producer. The transport
// MUST authenticate PlayerID and bind the game/revision before calling it, as
// with Inspector production/replacement quotes. AI receives only this result,
// never Inspector or State. Prepare one Inspector per immutable snapshot; no
// map clone/index rebuild, Apply, mutable probe, event, identity or RNG draw is
// performed per candidate. Missing current policy/unsupported pins return nil.
func (i *Inspector) OwnEconomicForecast(ctx context.Context, request OwnEconomicForecastRequest) (*OwnEconomicForecast, error) {
	if ctx == nil {
		return nil, fmt.Errorf("economic forecast requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i != nil && i.runtime != nil && i.runtime.NativeEconomy != nil {
		return i.OwnNativeEconomicForecast(ctx, request)
	}
	if i == nil || i.runtime == nil || i.runtime.PopulationVersion != rules.SharedPopulationVersion {
		return nil, nil
	}
	if request.Version != SharedEconomicForecastVersion || request.PlayerID == "" || request.Revision != i.state.Revision || request.Turn != i.state.Phase.Turn || request.RulesHash != i.state.Rules.ContentHash {
		return nil, fmt.Errorf("economic forecast identity/revision/pin mismatch")
	}
	player, ok := playerByIDValue(i.state, request.PlayerID)
	if !ok {
		return nil, fmt.Errorf("economic forecast actor unavailable")
	}
	nation := nationForID(&i.state, player.NationID)
	if nation == nil || nation.Workday == nil || nation.Wages == nil || nation.Rations == nil {
		return nil, nil
	}
	// Shared-nation ownership is not permission to disclose another actor's facts.
	for _, other := range i.state.Players {
		if other.ID != player.ID && other.NationID == player.NationID {
			return nil, nil
		}
	}
	social := EconomicSocialSettings{*nation.Workday, *nation.Wages, *nation.Rations}
	if request.Social != nil {
		social = *request.Social
	}
	for _, value := range []int{social.Workday, social.Wages, social.Rations} {
		if value < -2 || value > 2 {
			return nil, fmt.Errorf("invalid candidate social setting")
		}
	}
	if request.CityID == "" && request.Specialists != nil {
		return nil, fmt.Errorf("specialists require an owned city")
	}
	if request.CityID != "" {
		index, ok := i.cities[request.CityID]
		if !ok || i.state.Cities[index].OwnerID != player.ID {
			return nil, fmt.Errorf("economic forecast city unavailable")
		}
	}
	state := i.state
	state.Nations = append([]Nation(nil), i.state.Nations...)
	for index := range state.Nations {
		if state.Nations[index].ID == nation.ID {
			state.Nations[index].Workday = &social.Workday
			state.Nations[index].Wages = &social.Wages
			state.Nations[index].Rations = &social.Rations
		}
	}
	// Only records which can change need copying; nested maps/slices are read-only.
	state.Cities = append([]City(nil), i.state.Cities...)
	if request.Specialists != nil {
		index := i.cities[request.CityID]
		if _, err := conservedPopulation(state.Cities[index], request.Specialists); err != nil {
			return nil, err
		}
		state.Cities[index].Specialists = cloneIntMap(request.Specialists)
	}
	out := &OwnEconomicForecast{Request: request, Social: social, Treasury: nation.Gold, FranchiseProduction: nation.FranchiseProduction}
	out.Request.Specialists = cloneIntMap(request.Specialists)
	if request.Social != nil {
		value := *request.Social
		out.Request.Social = &value
	}
	out.ReadinessCost = readinessSupportCost(state, *nation, map[string]bool{player.ID: true}, i.runtime)
	for _, city := range state.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID != player.ID || request.CityID != "" && city.ID != request.CityID {
			continue
		}
		metrics, err := cityEconomicYieldWithRuntime(state, city, i.runtime)
		if err != nil {
			return nil, err
		}
		food := cityFoodConsumptionForNation(state, city)
		result := OwnEconomicCityForecast{ID: city.ID, Population: city.Population, Specialists: cloneIntMap(city.Specialists), ProducedFood: metrics.yield.Food, NetFood: metrics.yield.Food - food, GrossProduction: metrics.grossProduction, NetProduction: metrics.yield.Production, GrossGold: metrics.grossGold, NetGold: metrics.netGold, WagesNeeded: metrics.wages, BuildingUpkeep: metrics.upkeep, Happiness: cityHappiness(state, city)}
		for _, value := range []int{result.ProducedFood, result.NetFood, result.GrossProduction, result.NetProduction, result.GrossGold, result.NetGold, result.WagesNeeded, result.BuildingUpkeep, result.Happiness, out.Treasury, out.FranchiseProduction, out.ReadinessCost} {
			if int64(value) < -(1<<53) || int64(value) > 1<<53 {
				return nil, fmt.Errorf("economic forecast exceeds exact assessment range")
			}
		}
		out.Cities = append(out.Cities, result)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
