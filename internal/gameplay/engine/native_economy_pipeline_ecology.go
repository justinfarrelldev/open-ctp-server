package engine

import (
	"context"
	"fmt"
	"math"
)

const NativeCityEcologyVersion = "ctp2-source-city-ecology-v1"

type NativeCityEcologyState struct {
	Version    string `json:"version"`
	OwnerID    string `json:"owner_id"`
	CityID     string `json:"city_id"`
	RulesHash  string `json:"rules_hash"`
	Turn       int    `json:"turn"`
	Population int    `json:"population"`
	Industrial int    `json:"industrial"`
	Total      int    `json:"total"`
	FoodVat    int    `json:"food_vat"`
}

func (p *NativeCityEcologyState) UnmarshalJSON(raw []byte) error {
	type plain NativeCityEcologyState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeCityEcologyState(next)
	return nil
}
func validateNativeCityEcology(state State, city City) error {
	if city.NativeEconomy == nil || city.NativeEconomy.Ecology == nil {
		return nil
	}
	p := city.NativeEconomy.Ecology
	if p.Version != NativeCityEcologyVersion || p.OwnerID != city.OwnerID || p.CityID != city.ID || p.RulesHash != state.Rules.ContentHash || p.Turn < city.NativeEconomy.CreatedTurn || p.Turn > state.Phase.Turn {
		return fmt.Errorf("invalid native city ecology binding")
	}
	for _, v := range []int{p.Population, p.Industrial, p.Total, p.FoodVat} {
		if v < math.MinInt32 || v > math.MaxInt32 {
			return fmt.Errorf("native city ecology exceeds source integer")
		}
	}
	return nil
}

func advanceNativeCityEcology(state *State, city *City, i *NativeEconomicInspector) error {
	if city.NativeEconomy == nil || city.NativeEconomy.Ecology == nil {
		return ErrNativeEconomyUnavailable
	}
	nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
	if nation == nil {
		return ErrNativeEconomyUnavailable
	}
	effects, err := i.cityEffects(*city, *nation)
	if err != nil {
		return err
	}
	old := city.NativeEconomy.Ecology
	next := *old
	next.Turn = state.Phase.Turn
	next.Population = 0
	next.Industrial = 0
	next.Total = 0
	if !i.runtime.PollutionDisabled {
		difficulty := i.runtime.DifficultyEffects()
		if difficulty == nil {
			return ErrNativeEconomyUnavailable
		}
		coef := 0.0
		known := false
		for _, g := range i.runtime.NativeEconomy.PipelineGovernments {
			if g.ID == nation.GovernmentID {
				coef = g.PollutionCoefficient
				known = true
				break
			}
		}
		if !known {
			return ErrNativeEconomyUnavailable
		}
		p := difficulty.Pollution
		population := nativeStep(float64(max(0, city.Population-p.PopulationStart)*p.PopulationRatio), &err)
		production := nativeStep(float64(max(0, city.NativeEconomy.GrossProduction-p.ProductionStart)*p.ProductionRatio), &err)
		next.Population = nativeStep(float64(population)*coef, &err)
		next.Industrial = nativeStep(float64(production)*coef, &err)
		total := int64(next.Population) + int64(next.Industrial) + int64(next.FoodVat)
		total += int64(nativeStep(float64(next.Population)*effects.populationPollution, &err))
		total += int64(nativeStep(float64(next.Industrial)*effects.productionPollution, &err))
		total += int64(nativeStep(effects.flatPollution, &err))
		next.Total = nativeStep(float64(total), &err)
	}
	if err != nil {
		return err
	}
	city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
	city.NativeEconomy.Ecology = &next
	if err := validateNativeCityEcology(*state, *city); err != nil {
		return err
	}
	return applyNativeLocalPollution(state, city, i)
}

// Native geometry is the explicit server-rectangular projection of iterator
// rows/columns, NOT raw skew MapPoint storage. Actual CityOwner is the cell's
// influence-city ID. Keep POSITION multiplicity across wrapped small maps.
func (i *NativeEconomicInspector) nativeInfluencePositions(ctx context.Context, city City) ([]Tile, error) {
	size := i.runtime.NativeEconomy.Sizes[nativeSizeIndex(i.runtime.NativeEconomy, city.Population)]
	return i.nativeInfluencePositionsAtRadius(ctx, city, size.IntRadius)
}

func (i *NativeEconomicInspector) nativeInfluencePositionsAtRadius(ctx context.Context, city City, radius int) ([]Tile, error) {
	if ctx == nil {
		return nil, fmt.Errorf("native influence requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	center, known := i.centers[city.ID]
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	center, known = i.tileAt([2]int{center.X, center.Y})
	if !known || center.InfluenceCityID == "" || center.InfluenceCityID != city.ID {
		return nil, ErrNativeEconomyUnavailable
	}
	if radius < 0 || radius > 64 {
		return nil, ErrNativeEconomyUnavailable
	}
	positions := []Tile{}
	for dy := -radius; dy <= radius; dy++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for dx := -radius; dx <= radius; dx++ {
			point, valid := i.state.coordinate(center.X+dx, center.Y+dy)
			if !valid {
				continue
			}
			tile, known := i.tileAt(point)
			if known && tile.InfluenceCityID == center.InfluenceCityID {
				positions = append(positions, tile)
			}
		}
	}
	return positions, nil
}

func applyNativeLocalPollution(state *State, city *City, i *NativeEconomicInspector) error {
	constants := i.runtime.NativeEconomy.PipelineConstants
	total := city.NativeEconomy.Ecology.Total
	if i.runtime.PollutionDisabled || total < constants.LocalPollutionLevel {
		return nil
	}
	if i.runtime.NativeSourceEventsVersion != "" {
		// Source DoLocalPollution1129 owns warning/GrossPolluter SLIC and
		// radius KillTile work; the compatibility terrain mutation below is
		// not authority to omit those source callbacks or their chronology.
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if state.RetailRNG == nil {
		return fmt.Errorf("native local pollution requires actual global RNG")
	}
	chance := float64(total-constants.LocalPollutionLevel) * constants.LocalPollutionChance
	if float64(state.RetailRNG.Next(1000)) >= chance*1000 {
		return nil
	}
	ctx := context.Background()
	if i.live != nil {
		ctx = i.live.ctx
	}
	footprint, err := i.nativeInfluencePositions(ctx, *city)
	if err != nil {
		return err
	}
	if len(footprint) == 0 {
		return fmt.Errorf("native local pollution has empty footprint")
	}
	target := footprint[state.RetailRNG.Next(len(footprint))]
	if target.ID == city.TileID {
		return nil
	}
	terrain, known := i.runtime.Movement.Terrain(target.Terrain)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	land := false
	for _, domain := range terrain.Domains {
		land = land || domain == DomainLand
	}
	if !land {
		return nil
	}
	if _, known := i.runtime.Movement.Terrain("TERRAIN_DEAD"); !known {
		return fmt.Errorf("native TERRAIN_DEAD record missing")
	}
	if i.live != nil {
		index, known := i.live.tilesByID[target.ID]
		if !known {
			return ErrNativeEconomyUnavailable
		}
		state.Tiles[index].Terrain = "TERRAIN_DEAD"
	} else {
		for n := range state.Tiles {
			if state.Tiles[n].ID == target.ID {
				state.Tiles[n].Terrain = "TERRAIN_DEAD"
				break
			}
		}
		target.Terrain = "TERRAIN_DEAD"
		i.coordinates[[2]int{target.X, target.Y}] = target
	}
	removeOverlaysOnTile(state, target.ID)
	delete(i.overlays, target.ID)
	delete(i.effectiveTerrain, target.ID)
	return nil
}
