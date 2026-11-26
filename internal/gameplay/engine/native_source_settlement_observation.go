package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The row indices and sight belong to one read of one actor, never a later
// callback or a command application (even at the same revision).
type nativeSettlementCapture struct {
	retail.SettlementObservation
	visible  map[string]bool
	tileRows []int
}

func (f nativeSettlementCapture) sightFor(ctx context.Context, s State, actor string) map[string]bool {
	if ctx != context.Background() {
		return MovementSight(s, actor, true)
	}
	return f.visible
}

// Background settlement reads have no borrowed cancellation checkpoints. For
// any other context retain the original tile order, including hidden rows at
// which Err may revoke the operation or change a subsequent live read.
func (f nativeSettlementCapture) rowsFor(ctx context.Context, s State) (int, []int) {
	if ctx != context.Background() {
		return len(s.Tiles), nil
	}
	return len(f.tileRows), f.tileRows
}

// Numeric AI001/020 observer input, NOT private SettleMap cache/body authority.
// Current terrain/cities are refreshed ONLY inside the same actual geometric
// sight used by the viewer. Other OWN fog is conservative last-seen memory even
// at the same turn: turn equality alone does not prove current observation.
// MovementSight is NOT substituted for source sticky city-visibility history.
func nativeSourceSettlementObservation(ctx context.Context, state State, actor string, r *rules.RuntimeRules) (nativeSettlementCapture, error) {
	var frame nativeSettlementCapture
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
	world := movementSightCache.world(state, sightOverrides(state))
	visible := world.query(state, actor, true)
	frame.visible = visible
	rows := []FogObservation{}
	geometryIDs := map[string]bool{}
	for _, seen := range state.Fog {
		if seen.PlayerID != actor {
			continue
		}
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		if geometryIDs[seen.TileID] || seen.Turn < 1 || seen.Turn > state.Phase.Turn {
			return frame, fmt.Errorf("invalid own settlement observation")
		}
		geometryIDs[seen.TileID] = true
		if !visible[seen.TileID] {
			rows = append(rows, seen)
		}
	}
	currentCities := map[string]City{}
	for _, city := range state.Cities {
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		if !observedPhysicalCity(state, actor, visible, city) {
			continue
		}
		if city.ID == "" || city.Population < 0 {
			return frame, fmt.Errorf("invalid authorized settlement city")
		}
		if _, duplicate := currentCities[city.TileID]; duplicate {
			return frame, fmt.Errorf("duplicate authorized settlement city site")
		}
		currentCities[city.TileID] = city
		geometryIDs[city.TileID] = true
	}
	points := map[string][2]int{}
	if ctx == context.Background() {
		frame.tileRows = orderedObserverRows(state, world, visible, geometryIDs)
	}
	count, indices := frame.rowsFor(ctx, state)
	for i := 0; i < count; i++ {
		index := i
		if indices != nil {
			index = indices[i]
		}
		tile := state.Tiles[index]
		if err := ctx.Err(); err != nil {
			return frame, err
		}
		if !visible[tile.ID] && !geometryIDs[tile.ID] {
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
		cell.Land, cell.LandKnown = nativeSettlementTerrainDomain(seen.Terrain, r)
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

// Observing terrain is not proof that its foreign city object is detected.
// Legacy worlds without native vision records use the ordinary sight rule.
func observedPhysicalCity(s State, actor string, visible map[string]bool, c City) bool {
	if c.OwnerID == actor {
		return true
	}
	if !visible[c.TileID] {
		return false
	}
	if c.NativeEconomy == nil {
		return s.NativeSourceTurn == nil
	}
	p, ok := playerByIDValue(s, actor)
	v := c.NativeEconomy.Vision
	return ok && p.NativeIndex != nil && *p.NativeIndex >= 0 && *p.NativeIndex < rules.OriginalMaxPlayers && v != nil && v.Version == nativeUnitVisionVersion && (v.Direct|v.Temporary)&(1<<uint(*p.NativeIndex)) != 0
}

func nativeSettlementTerrainDomain(id string, r *rules.RuntimeRules) (land, known bool) {
	terrain, ok := r.Movement.Terrain(id)
	if !ok {
		return false, false
	}
	land = slices.Contains(terrain.Domains, DomainLand)
	water := slices.Contains(terrain.Domains, DomainSea)
	return land, land != water
}

// Derive the ordinary site's observed geometry before applying score, spacing
// and goal quotas. Checking only the winners lets an unusable winner displace
// an eligible runner-up. Hidden owner/influence and foreign centers never enter.
func nativeSettlementOpenSites(ctx context.Context, state State, actor string, frame nativeSettlementCapture) (map[string]bool, error) {
	visible := frame.sightFor(ctx, state, actor)
	adjacent := make(map[[2]int]bool)
	for _, city := range frame.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.Stale {
			continue
		}
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if point, ok := state.coordinate(city.X+dx, city.Y+dy); ok {
					adjacent[point] = true
				}
			}
		}
	}
	open := make(map[string]bool, len(visible))
	count, indices := frame.rowsFor(ctx, state)
	for i := 0; i < count; i++ {
		index := i
		if indices != nil {
			index = indices[i]
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t := &state.Tiles[index]
		if visible[t.ID] && t.OwnerID == "" && t.InfluenceCityID == "" && !adjacent[[2]int{t.X, t.Y}] {
			open[t.ID] = true
		}
	}
	for _, unit := range state.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if open[unit.TileID] && nativeSettlementOccupantBlocks(state, visible, actor, unit) {
			delete(open, unit.TileID)
		}
	}
	return open, nil
}

func nativeSettlementOccupantBlocks(state State, visible map[string]bool, actor string, u Unit) bool {
	return u.OwnerID != actor && u.TransportID == "" && !u.InSpace && MovementUnitVisible(state, actor, visible, u)
}
