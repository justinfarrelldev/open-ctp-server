package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// SourceMovementCellReader is ephemeral preparation for ONE immutable routing or
// projection state. Rebuild after any callback/world mutation. It grants no
// actor, work-CAS, command, occupancy, allowance or fuel authority.
type SourceMovementCellReader struct {
	state        State
	runtime      *rules.RuntimeRules
	actor        string
	connectivity *rules.PreparedNativeConnectivity
	overlays     map[string][]TileOverlay
	cities       map[string]string
	cells        map[string]*rules.SourceMovementCell
	boatsRead    bool
	boats        bool
	boatsErr     error
}

func PrepareSourceMovementCells(state State, runtime *rules.RuntimeRules, actor string) (*SourceMovementCellReader, error) {
	if runtime == nil || runtime.NativeConnectivity == nil {
		return nil, nil
	}
	prepared, err := rules.PrepareNativeConnectivity(runtime.NativeConnectivity)
	if err != nil || prepared == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	out := &SourceMovementCellReader{state: state, runtime: runtime, actor: actor, connectivity: prepared, overlays: map[string][]TileOverlay{}, cities: map[string]string{}, cells: map[string]*rules.SourceMovementCell{}}
	for _, overlay := range state.Overlays {
		out.overlays[overlay.TileID] = append(out.overlays[overlay.TileID], overlay)
	}
	for _, city := range state.Cities {
		if _, known := out.cities[city.TileID]; !known {
			out.cities[city.TileID] = city.OwnerID
		}
	}
	return out, nil
}

// Cell exposes current permission facts only. Publishers must retain current-
// sight filtering. Missing selected native history never falls back to Domain.
// Returned facts are owned; this reader is local to one synchronous operation.
func (c *SourceMovementCellReader) Cell(tile Tile) (*rules.SourceMovementCell, error) {
	if c == nil {
		return nil, nil
	}
	if prior := c.cells[tile.ID]; prior != nil {
		copy := *prior
		return &copy, nil
	}
	facts, err := c.read(tile)
	if err != nil {
		return nil, err
	}
	c.cells[tile.ID] = facts
	copy := *facts
	return &copy, nil
}
func (c *SourceMovementCellReader) read(tile Tile) (*rules.SourceMovementCell, error) {
	state, runtime := c.state, c.runtime
	facts := &rules.SourceMovementCell{}
	if owner, known := c.cities[tile.ID]; known && owner == c.actor {
		facts.OwnCity = true
		return facts, nil
	}
	if runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		tile.Terrain = effectiveTerrainAtTile(state, tile)
	}
	cell, known := c.connectivity.Cell(tile.Terrain, nil)
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := validateSourceCellEnvironment(state, tile); err != nil {
		return nil, err
	}
	facts.Movement = cell.Movement
	if tile.NativeEnvironment != nil {
		facts.Movement = tile.NativeEnvironment.Movement
	} else if runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
		return nil, ErrNativeEconomyUnavailable
	}
	if runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion && len(state.TradeRoutes) > 0 && cell.Movement&rules.NativeMoveTrade == 0 {
		facts.Movement &^= rules.NativeMoveTrade
	}
	cleared := tile.NativeEnvironment != nil && tile.NativeEnvironment.CanalTunnelCleared
	indexed := state
	indexed.Overlays = c.overlays[tile.ID]
	improvements, err := sourceCurrentPermissionImprovements(indexed, runtime, c.connectivity, tile, cleared)
	if err != nil {
		return nil, err
	}
	facts.Road = len(improvements) > 0
	if facts.Movement&rules.NativeMoveSea != 0 {
		if !c.boatsRead {
			c.boats, c.boatsErr = sourceAllBoatsDeepWater(state, runtime, c.actor)
			c.boatsRead = true
		}
		if c.boatsErr != nil {
			return nil, c.boatsErr
		}
		facts.AllBoatsDeepWater = c.boats
	}
	return facts, nil
}

func SourceMovementCellForTile(state State, runtime *rules.RuntimeRules, actor string, tile Tile) (*rules.SourceMovementCell, error) {
	reader, err := PrepareSourceMovementCells(state, runtime, actor)
	if err != nil {
		return nil, err
	}
	return reader.Cell(tile)
}
func sourceMovementMasksAllow(runtime *rules.RuntimeRules, movers []*Unit, facts *rules.SourceMovementCell) (bool, error) {
	if facts == nil {
		return false, ErrNativeEconomyUnavailable
	}
	if facts.OwnCity {
		return true, nil
	}
	if len(movers) > maxArmySize {
		return false, ErrObstructed
	}
	var storage [maxArmySize]rules.NativeMovementMask
	movements := storage[:0]
	for _, member := range movers {
		definition, known := runtime.Unit(member.TypeID)
		if !known || definition.Mobility == nil || rules.ValidateRuntimeUnitMobility(definition.Mobility) != nil {
			return false, ErrNativeEconomyUnavailable
		}
		movements = append(movements, definition.Mobility.Movement)
	}
	return rules.SourceMovementMasksCanEnter(movements, *facts), nil
}
func sourceMovementTerrainEnterable(state State, runtime *rules.RuntimeRules, actor string, movers []*Unit, to Tile) (bool, error) {
	facts, err := SourceMovementCellForTile(state, runtime, actor, to)
	if err != nil {
		return false, err
	}
	return sourceMovementMasksAllow(runtime, movers, facts)
}
