package engine

import (
	"context"
	"fmt"
	"math"
)

type nativeTerrainCollectionRings struct {
	fullRadius, partialRadius, radius int
	ratio                             float64
}

// ONE AI-065 corrected terrain-working ring selection for ordinary yield and
// actual resource collection. Physical city-size influence remains separate.
func (i *NativeEconomicInspector) terrainCollectionRings(city City, workers int) (nativeTerrainCollectionRings, error) {
	sizes := i.runtime.NativeEconomy.Sizes
	total := int64(workers) + int64(city.Specialists["POP_SLAVE"])
	if workers < 0 || total < 0 || total > math.MaxInt32 || total > int64(city.Population) || len(sizes) == 0 {
		return nativeTerrainCollectionRings{}, fmt.Errorf("invalid native terrain-working population")
	}
	full, partial := -1, 0
	for n, size := range sizes {
		if total >= int64(size.MaxWorkers) {
			full = n
			partial = n + 1
		}
	}
	result := nativeTerrainCollectionRings{radius: sizes[min(partial, len(sizes)-1)].IntRadius}
	fullWorkers := 0
	if full >= 0 {
		result.fullRadius = sizes[full].SquaredRadius
		fullWorkers = sizes[full].MaxWorkers
	}
	if partial < len(sizes) {
		result.partialRadius = sizes[partial].SquaredRadius
		if num := int(total) - fullWorkers; num > 0 {
			span := sizes[partial].MaxWorkers - fullWorkers
			if span <= 0 {
				return nativeTerrainCollectionRings{}, fmt.Errorf("native partial radius has zero worker span")
			}
			result.ratio = float64(num) / float64(span)
		}
	}
	return result, nil
}

// collectGoods is a pure current-snapshot calculation. Only the actual ordinary
// collection callback below may publish it; forecasts never change counters.
func (i *NativeEconomicInspector) collectGoods(ctx context.Context, city City, workers int) (*NativeCityGoods, error) {
	rings, err := i.terrainCollectionRings(city, workers)
	if err != nil {
		return nil, err
	}
	return i.collectGoodsAtRadius(ctx, city, rings.radius)
}

func (i *NativeEconomicInspector) collectGoodsAtRadius(ctx context.Context, city City, radius int) (*NativeCityGoods, error) {
	if city.NativeEconomy == nil || city.NativeEconomy.Goods == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := validateNativeCityGoods(city.NativeEconomy.Goods, i.runtime); err != nil {
		return nil, err
	}
	positions, err := i.nativeInfluencePositionsAtRadius(ctx, city, radius)
	if err != nil {
		return nil, err
	}
	result := cloneNativeCityGoods(city.NativeEconomy.Goods)
	slots := make(map[string]int, len(result.Resources))
	for n, row := range result.Resources {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		slots[row.ID] = n
		result.Resources[n].Collecting = 0
	}
	for _, tile := range positions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if tile.GoodID == "" {
			continue
		}
		n, known := slots[tile.GoodID]
		if !known {
			return nil, fmt.Errorf("collected good lacks source record")
		}
		if result.Resources[n].Collecting == math.MaxInt32 {
			return nil, fmt.Errorf("city resource count overflow")
		}
		result.Resources[n].Collecting++
	}
	return result, nil
}

func (c *nativeAnnualContext) collectCityGoods(city *City, workers int) error {
	if c.inspector.runtime.NativeGoods == nil {
		return nil
	}
	if c.state.NativeSourcePreflight {
		return fmt.Errorf("probe cannot publish city collection")
	}
	goods, err := c.inspector.collectGoods(c.ctx, *city, workers)
	if err != nil {
		return err
	}
	if err := c.ctx.Err(); err != nil {
		return err
	}
	city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
	city.NativeEconomy.Goods = goods
	return nil
}
