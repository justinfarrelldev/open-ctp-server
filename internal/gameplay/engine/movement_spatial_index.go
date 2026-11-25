package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Immutable preparation for ONE routing state. Caller first applies the exact
// viewer detection filter; this index never imports undisclosed live occupants.
// Integer handles avoid another large Tile copy per map entry.
type movementSpatialIndex struct {
	sourceCells *SourceMovementCellReader
	sourceError error
	geometry    *movementRouteGeometry
	legacy      bool
	actor       string
	tiles       []Tile
	byID        map[string]int
	coordinates map[[2]int]int
	enemies     map[string]bool
	occupants   map[string]int
	cityOwners  map[string]string
	zoc         map[string]bool
}

func prepareMovementSpatialIndex(state State, actor string, runtime *rules.RuntimeRules) *movementSpatialIndex {
	return prepareMovementSpatialIndexWithGeometry(state, actor, runtime, prepareMovementRouteGeometry(state, nil))
}

func prepareMovementSpatialIndexWithGeometry(state State, actor string, runtime *rules.RuntimeRules, geometry *movementRouteGeometry) *movementSpatialIndex {
	index := &movementSpatialIndex{geometry: geometry, legacy: geometry.ambiguous, actor: actor, tiles: state.Tiles, byID: geometry.byID, coordinates: geometry.coordinates, enemies: map[string]bool{}, occupants: map[string]int{}, cityOwners: map[string]string{}, zoc: map[string]bool{}}
	index.sourceCells, index.sourceError = PrepareSourceMovementCells(state, runtime, actor)
	for _, city := range state.Cities {
		if _, exists := index.cityOwners[city.TileID]; !exists {
			index.cityOwners[city.TileID] = city.OwnerID
		}
	}
	for _, unit := range state.Units {
		if unit.OwnerID != actor {
			index.enemies[unit.TileID] = true
		}
		if unit.TransportID == "" {
			index.occupants[unit.TileID]++
		}
		if runtime == nil || !runtime.Movement.Configured || !runtime.Movement.ZOCStopsPath || unit.OwnerID == actor || !unit.ZOC || unit.TransportID != "" {
			continue
		}
		n, known := index.byID[unit.TileID]
		if !known {
			continue
		}
		source := index.tiles[n]
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				point, valid := state.coordinate(source.X+dx, source.Y+dy)
				if !valid {
					continue
				}
				target, known := index.coordinates[point]
				if known && state.adjacent(source, index.tiles[target]) {
					index.zoc[index.tiles[target].ID] = true
				}
			}
		}
	}
	return index
}
func (i *movementSpatialIndex) inEnemyZOC(state State, runtime *rules.RuntimeRules, actor string, to Tile, domains []string) bool {
	if actor != i.actor {
		return false
	}
	if i.legacy {
		return inEnemyZOC(state, runtime, actor, to.ID, domains)
	}
	return runtime != nil && runtime.Movement.Configured && runtime.Movement.ZOCStopsPath && i.zoc[to.ID] && domainCanEnter(runtime, domains, effectiveTerrainAtTile(state, to))
}
func (i *movementSpatialIndex) canEnter(state State, runtime *rules.RuntimeRules, actor string, movers []*Unit, domains []string, to Tile) bool {
	if actor != i.actor {
		return false
	}
	terrain := ""
	if n, known := i.byID[to.ID]; known {
		terrain = effectiveTerrainAtTile(state, state.Tiles[n])
	}
	if runtime != nil && runtime.NativeConnectivity != nil {
		if i.sourceError != nil || !CanAccessMovementTerrain(state, runtime, actor, to) || i.enemies[to.ID] {
			return false
		}
		facts, err := i.sourceCells.Cell(to)
		if err != nil {
			return false
		}
		allowed, err := sourceMovementMasksAllow(runtime, movers, facts)
		if err != nil || !allowed {
			return false
		}
	} else if !movementTerrainEnterable(state, runtime, actor, movers, domains, to, terrain) || i.enemies[to.ID] {
		return false
	}
	if runtime.Movement.RetailMovementVersion != 1 {
		return true
	}
	owner, city := i.cityOwners[to.ID]
	return movementRetailDestinationEnterable(runtime, movers, i.occupants[to.ID], city && owner != actor)
}
