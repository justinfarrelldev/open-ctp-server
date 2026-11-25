package engine

import (
	"fmt"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type sourceCityRings struct {
	intRadius, fullSquared, partialSquared int
	partialUtilization                     float64
}

// GetFullAndPartialRadii selects a worker-based radius independently of
// physical population influence. Reserved slaves count once (AI-065).
func sourceCityCollectionRings(policy *rules.RuntimeCityTerritory, workers int) sourceCityRings {
	thresholds := policy.Collection.MaxWorkers
	full := -1
	for i, threshold := range thresholds {
		if workers < threshold {
			break
		}
		full = i
	}
	partial := full + 1
	rings := sourceCityRings{intRadius: policy.Sizes[min(partial, len(thresholds)-1)].IntRadius}
	fullWorkers := 0
	if full >= 0 {
		fullWorkers = thresholds[full]
		rings.fullSquared = policy.Sizes[full].SquaredRadius
	}
	if partial < len(thresholds) {
		rings.partialSquared = policy.Sizes[partial].SquaredRadius
		if workers > fullWorkers {
			rings.partialUtilization = float64(workers-fullWorkers) / float64(thresholds[partial]-fullWorkers)
		}
	}
	return rings
}

func sourceCityCollectionSelected(r *rules.RuntimeRules) bool {
	return r != nil && r.NativeEconomy == nil && !nativeSourceTurnSelected(r) && r.CityTerritory != nil && r.CityTerritory.Collection != nil
}

// The source collects goods throughout the actual worker-partial iterator even
// when partial terrain utilization is zero. The compatibility display remains a
// distinct, sorted commodity list, NOT fabricated native resource counters.
func collectSourceCityResources(state State, city City, r *rules.RuntimeRules) (Yield, []string, error) {
	if !sourceCityCollectionSelected(r) || rules.ValidateCityTerritory(r.CityTerritory) != nil || r.Movement.CityCenterYieldVersion != rules.AdditiveCityCenterYieldVersion {
		return Yield{}, nil, fmt.Errorf("source city collection unavailable")
	}
	workers, err := conservedPopulation(city, city.Specialists)
	if err != nil {
		return Yield{}, nil, err
	}
	rings := sourceCityCollectionRings(r.CityTerritory, workers)
	center, ok := tileByID(state, city.TileID)
	if !ok || center.InfluenceCityID != city.ID || center.OwnerID != city.OwnerID || len(state.Tiles) > 1<<20 {
		return Yield{}, nil, fmt.Errorf("source city collection requires actual center influence")
	}
	if state.Topology != nil {
		if err := state.Topology.Validate(); err != nil {
			return Yield{}, nil, err
		}
	}
	var sums [2][3]int64
	seen := map[string]bool{}
	positions := map[[2]int]bool{}
	commodities := map[string]bool{}
	for _, tile := range state.Tiles {
		if tile.InfluenceCityID != city.ID {
			continue
		}
		if tile.OwnerID != city.OwnerID || seen[tile.ID] || tile.ID == "" || tile.X < math.MinInt32 || tile.X > math.MaxInt32 || tile.Y < math.MinInt32 || tile.Y > math.MaxInt32 {
			return Yield{}, nil, fmt.Errorf("ambiguous source collection cell")
		}
		seen[tile.ID] = true
		point := [2]int{tile.X, tile.Y}
		if positions[point] || state.Topology != nil && (tile.X < 0 || tile.Y < 0 || tile.X >= state.Topology.Width || tile.Y >= state.Topology.Height) {
			return Yield{}, nil, fmt.Errorf("aliased or noncanonical source collection coordinate")
		}
		positions[point] = true
		dx, dy := state.TileDelta(center, tile)
		// No potentially overflowing square is needed for a far-away claim.
		if dx < -rings.intRadius || dx > rings.intRadius || dy < -rings.intRadius || dy > rings.intRadius {
			continue
		}
		if tile.GoodID != "" {
			commodities[tile.GoodID] = true
		}
		distance := dx*dx + dy*dy
		ring := 0
		if distance > rings.fullSquared {
			if distance > rings.partialSquared {
				continue
			}
			ring = 1
		}
		var value Yield
		if tile.ID == city.TileID {
			value, err = cityTileYieldAtTile(state, tile, r)
		} else {
			value, err = terrainYieldAtTile(state, tile, r)
		}
		if err != nil {
			return Yield{}, nil, err
		}
		for k, v := range [3]int{value.Food, value.Production, value.Gold} {
			sums[ring][k] += int64(v)
			if sums[ring][k] < math.MinInt32 || sums[ring][k] > math.MaxInt32 {
				return Yield{}, nil, fmt.Errorf("source collection terrain sum overflow")
			}
		}
	}
	var output [3]int
	for k := range output {
		value := float64(sums[0][k]) + math.Ceil(rings.partialUtilization*float64(sums[1][k]))
		if value < math.MinInt32 || value > math.MaxInt32 {
			return Yield{}, nil, fmt.Errorf("source collection utilization overflow")
		}
		output[k] = int(value)
	}
	if city.Rioting {
		output[2] = 0
	}
	goods := make([]string, 0, len(commodities))
	for id := range commodities {
		goods = append(goods, id)
	}
	sort.Strings(goods)
	return Yield{Food: output[0], Production: output[1], Gold: output[2]}, goods, nil
}

// CityData::Initialize seeds ONLY the center resource. Surrounding resources
// become collecting goods at the real subsequent CollectResources pass.
func initialCityGoods(state State, tileID string, r *rules.RuntimeRules) []string {
	if !sourceCityCollectionSelected(r) {
		return cityGoodsInRadius(state, tileID)
	}
	if tile, ok := tileByID(state, tileID); ok && tile.GoodID != "" {
		return []string{tile.GoodID}
	}
	return []string{}
}
