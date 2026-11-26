package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Command-local geometry only. Movement bodies may change tile contents but do
// not change tile identity/coordinates/order. Replacing the slice rebuilds these
// integer handles. NEVER retain this across commands, loaders or world edits.
type movementRouteGeometry struct {
	ambiguous           bool // legacy duplicate IDs/coordinates require ordinary semantics
	negativeCoordinates bool
	maxX, maxY          int
	tiles               []Tile
	byID                map[string]int
	coordinates         map[[2]int]int
}

func prepareMovementRouteGeometry(s State, previous *movementRouteGeometry) *movementRouteGeometry {
	if previous != nil && len(previous.tiles) == len(s.Tiles) && (len(s.Tiles) == 0 || &previous.tiles[0] == &s.Tiles[0]) {
		return previous
	}
	result := &movementRouteGeometry{tiles: s.Tiles, byID: make(map[string]int, len(s.Tiles)), coordinates: make(map[[2]int]int, len(s.Tiles))}
	for n := range s.Tiles {
		tile := &s.Tiles[n]
		result.maxX, result.maxY = max(result.maxX, tile.X), max(result.maxY, tile.Y)
		result.negativeCoordinates = result.negativeCoordinates || tile.X < 0 || tile.Y < 0
		if _, exists := result.byID[tile.ID]; exists {
			result.ambiguous = true
		} else {
			result.byID[tile.ID] = n
		}
		point := [2]int{tile.X, tile.Y}
		if _, exists := result.coordinates[point]; exists {
			result.ambiguous = true
		}
		result.coordinates[point] = n
	}
	return result
}

type movementRouteGroup struct {
	movers         []*Unit
	domains        []string
	armyMax        int
	allAir, pretty bool
}

// Prepared for ONE current step: budgets/detection/ownership/ZOC are never
// borrowed from the previous step's preparation, even on a cached direct prefix.
type preparedMovementRoute struct {
	avoidForeignTerritory bool     // own/neutral settlement routing; not a movement authority rule
	path                  []string // actual full-search target path; never a command/permission
	state                 State
	order                 MovementOrder
	runtime               *rules.RuntimeRules
	visible               map[string]bool
	known                 State
	spatial               *movementSpatialIndex
	group                 movementRouteGroup
}

func prepareMovementRoute(s State, order MovementOrder, runtime *rules.RuntimeRules, geometry *movementRouteGeometry) (*preparedMovementRoute, bool) {
	if runtime == nil {
		return nil, false
	}
	visible := MovementSight(s, order.PlayerID, true)
	known := s
	known.Units = nil
	for _, unit := range s.Units {
		if MovementUnitVisible(s, order.PlayerID, visible, unit) {
			known.Units = append(known.Units, unit)
		}
	}
	group, ok := prepareMovementGroup(s, order, runtime)
	if !ok {
		return nil, false
	}
	geometry = prepareMovementRouteGeometry(s, geometry)
	return &preparedMovementRoute{state: s, order: order, runtime: runtime, visible: visible, known: known, spatial: prepareMovementSpatialIndexWithGeometry(known, order.PlayerID, runtime, geometry), group: group}, true
}
func prepareMovementGroup(s State, order MovementOrder, runtime *rules.RuntimeRules) (movementRouteGroup, bool) {
	leader, ok := unitByID(s, order.UnitID)
	if !ok {
		return movementRouteGroup{}, false
	}
	group := movementRouteGroup{domains: movementDomains(s, *leader), armyMax: int(^uint(0) >> 1), allAir: true}
	for _, id := range order.UnitIDs {
		member, ok := unitByID(s, id)
		if !ok {
			return movementRouteGroup{}, false
		}
		group.movers = append(group.movers, member)
		allowance := member.MaxMovement
		if definition, ok := runtime.Unit(member.TypeID); ok {
			allowance = definition.Movement
		}
		if allowance < 1 {
			allowance = runtime.Starter.Movement
		}
		group.armyMax = min(group.armyMax, max(1, allowance))
		group.allAir = group.allAir && member.Domain == DomainAir
	}
	if len(group.movers) == 0 {
		return movementRouteGroup{}, false
	}
	player, _ := playerByIDValue(s, order.PlayerID)
	group.pretty = player.Controller != ControllerAI
	return group, true
}
func (g movementRouteGroup) possible(s State, runtime *rules.RuntimeRules, cost int) bool {
	for _, member := range g.movers {
		stepCost := UnitStepCost(runtime.Movement.RetailMovementVersion, member.Domain, cost)
		if member.MaxFuel > 0 && (member.MaxFuel < stepCost || (member.Fuel < stepCost && !unitCanRefuel(s, *member))) {
			return false
		}
		if runtime.Movement.RetailMovementVersion != 1 && refreshedUnitMovement(s, *member, runtime.Starter.Movement) < stepCost {
			return false
		}
	}
	return true
}
