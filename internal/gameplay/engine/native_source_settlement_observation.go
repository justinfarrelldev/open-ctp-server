package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Numeric AI001/020 observer input, NOT private SettleMap cache/body authority.
// Current terrain/cities are refreshed ONLY inside the same actual geometric
// sight used by the viewer. Other OWN fog is conservative last-seen memory even
// at the same turn: turn equality alone does not prove current observation.
// MovementSight is NOT substituted for source sticky city-visibility history.
func nativeSourceSettlementObservation(ctx context.Context, state State, actor string, r *rules.RuntimeRules) (retail.SettlementObservation, error) {
	var frame retail.SettlementObservation
	if ctx == nil || actor == "" || r == nil || state.Topology == nil {
		return frame, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return frame, err
	}
	if err := state.Topology.Validate(); err != nil {
		return frame, err
	}
	frame.Grid = retail.AnalysisGridConfig{Width: state.Topology.Width, Height: state.Topology.Height, Resolution: 1, WrapX: state.Topology.WrapX(), WrapY: state.Topology.WrapY()}
	if err := retail.ValidateAnalysisGridConfig(frame.Grid); err != nil {
		return frame, err
	}
	if err := rules.ValidateCityTerritory(r.CityTerritory); err != nil {
		return frame, err
	}
	visible := MovementSight(state, actor, true)
	rows := []FogObservation{}
	wanted := map[string]bool{}
	remembered := map[string]bool{}
	for _, seen := range state.Fog {
		if seen.PlayerID != actor {
			continue
		}
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		if remembered[seen.TileID] || seen.Turn < 1 || seen.Turn > state.Phase.Turn {
			return frame, fmt.Errorf("invalid own settlement observation")
		}
		remembered[seen.TileID] = true
		if !visible[seen.TileID] {
			rows = append(rows, seen)
			wanted[seen.TileID] = true
		}
	}
	currentCities := map[string]City{}
	for _, city := range state.Cities {
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		if city.OwnerID != actor && !visible[city.TileID] {
			continue
		}
		if city.ID == "" || city.Population < 0 {
			return frame, fmt.Errorf("invalid authorized settlement city")
		}
		if _, duplicate := currentCities[city.TileID]; duplicate {
			return frame, fmt.Errorf("duplicate authorized settlement city site")
		}
		currentCities[city.TileID] = city
		wanted[city.TileID] = true
	}
	points := map[string][2]int{}
	for _, tile := range state.Tiles {
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		if !wanted[tile.ID] && !visible[tile.ID] {
			continue
		}
		if _, duplicate := points[tile.ID]; duplicate || tile.X < 0 || tile.Y < 0 || tile.X >= frame.Grid.Width || tile.Y >= frame.Grid.Height {
			return frame, fmt.Errorf("invalid observed settlement handle geometry")
		}
		points[tile.ID] = [2]int{tile.X, tile.Y}
		if !visible[tile.ID] {
			continue
		}
		// The same owned observation boundary/formula as visibility.Update; no
		// hidden canonical terrain/good/river or foreign city supplies these flags.
		row := FogObservation{PlayerID: actor, TileID: tile.ID, Turn: state.Phase.Turn, Terrain: effectiveTerrainAtTile(state, tile), River: &tile.River, GoodID: &tile.GoodID}
		if city, known := currentCities[tile.ID]; known {
			row.CityID = city.ID
			row.CityOwnerID = city.OwnerID
			population := city.Population
			row.CityPopulation = &population
		}
		rows = append(rows, row)
	}
	if len(rows) > retail.MaxAnalysisGridCells {
		return frame, fmt.Errorf("settlement observations exceed work bound")
	}
	radius := func(population *int) *int {
		if population == nil || r.CityTerritory == nil {
			return nil
		}
		value := r.CityTerritory.SizeForPopulation(*population).IntRadius
		return &value
	}
	cityIDs := map[string][2]int{}
	addCity := func(id string, point [2]int, population *int, stale bool) error {
		if id == "" {
			return fmt.Errorf("missing observed settlement city identity")
		}
		if prior, exists := cityIDs[id]; exists {
			if prior != point {
				return fmt.Errorf("observed city identity moved")
			}
			return nil
		}
		cityIDs[id] = point
		frame.Cities = append(frame.Cities, retail.SettlementObservedCity{ID: id, X: point[0], Y: point[1], InfluenceRadius: radius(population), Stale: stale})
		return nil
	}
	for _, seen := range rows {
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		point, known := points[seen.TileID]
		if !known {
			return frame, fmt.Errorf("unknown own observed settlement handle")
		}
		stale := !visible[seen.TileID]
		// Own current city facts take precedence over stale fog at the same
		// site, even when actual current terrain sight is unavailable.
		ownCity := currentCities[seen.TileID].OwnerID == actor
		if seen.CityID != "" && (!stale || !ownCity) {
			if seen.CityOwnerID == "" || seen.CityPopulation != nil && *seen.CityPopulation < 0 {
				return frame, fmt.Errorf("invalid observed settlement city facts")
			}
			if err := addCity(seen.CityID, point, seen.CityPopulation, stale); err != nil {
				return frame, err
			}
		}
		cell := retail.SettlementObservedCell{ID: seen.TileID, X: point[0], Y: point[1], Stale: stale}
		if terrain, known := r.Movement.Terrain(seen.Terrain); known {
			land, water := false, false
			for _, domain := range terrain.Domains {
				land = land || domain == DomainLand
				water = water || domain == DomainSea
			}
			cell.Land, cell.LandKnown = land, land != water
		}
		if seen.River != nil && seen.GoodID != nil {
			if value, known := r.Movement.CellSettlementScore(seen.Terrain, seen.CityID != "", *seen.River, *seen.GoodID != ""); known {
				cell.Score = &value
			}
		}
		frame.Cells = append(frame.Cells, cell)
	}
	// Own current cities are authorized even with legacy missing fog. Never
	// manufacture a terrain score at a missing handle or silently drop a center.
	for _, city := range state.Cities {
		if city.OwnerID != actor {
			continue
		}
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		point, known := points[city.TileID]
		if !known {
			return frame, fmt.Errorf("own settlement city handle unknown")
		}
		if err := addCity(city.ID, point, &city.Population, false); err != nil {
			return frame, err
		}
	}
	if len(frame.Cities) > retail.MaxAnalysisGridCells-len(frame.Cells) {
		return frame, fmt.Errorf("settlement observation exceeds work bound")
	}
	return frame, ctx.Err()
}
