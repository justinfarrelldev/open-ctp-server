package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"slices"
)

// SourceCellStackCanEnter implements CellUnitList::CanEnter37–96 against an
// actual complete source cell roster, not an army subset or planning move.
func SourceCellStackCanEnter(state State, runtime *rules.RuntimeRules, ids []string, tile Tile) (bool, error) {
	prepared, err := prepareSourceCellStackMovement(state, runtime)
	if err != nil {
		return false, err
	}
	return prepared.cell(state, ids, tile)
}

type sourceCellStackMovement struct {
	physical                                  *SourcePhysicalRosterReader
	currentMovementKnownFromActualMakeBeaches bool
	runtime                                   *rules.RuntimeRules
	connectivity                              *rules.PreparedNativeConnectivity
	units                                     map[string]Unit
	tiles                                     map[string]Tile
	cities                                    map[string]City
	overlays                                  map[string][]TileOverlay
	mobility                                  map[string]*rules.RuntimeUnitMobility
}

// Ephemeral indexes are prepared once for a real batch. Physical rosters stay
// live through stable deletion; this is not a persisted roster or AI history.
func prepareSourceCellStackMovement(state State, runtime *rules.RuntimeRules) (*sourceCellStackMovement, error) {
	physical, err := PrepareSourcePhysicalRosters(state)
	if err != nil {
		return nil, err
	}
	out := &sourceCellStackMovement{physical: physical, runtime: runtime, units: make(map[string]Unit, len(state.Units)), tiles: make(map[string]Tile, len(state.Tiles)), cities: make(map[string]City, len(state.Cities))}
	out.overlays = map[string][]TileOverlay{}
	for _, overlay := range state.Overlays {
		out.overlays[overlay.TileID] = append(out.overlays[overlay.TileID], overlay)
	}
	out.mobility = map[string]*rules.RuntimeUnitMobility{}
	if runtime != nil {
		for _, unit := range runtime.Units {
			out.mobility[unit.ID] = unit.Mobility
		}
	}
	for _, unit := range state.Units {
		out.units[unit.ID] = unit
	}
	for _, tile := range state.Tiles {
		out.tiles[tile.ID] = tile
	}
	for _, city := range state.Cities {
		out.cities[city.TileID] = city
	}
	return out, nil
}

func (c *sourceCellStackMovement) cell(state State, ids []string, tile Tile) (bool, error) {
	runtime := c.runtime
	actual, err := c.physical.Cell(tile.ID)
	if err != nil || !slices.Equal(actual, ids) {
		return false, ErrNativePhysicalOrderUnknown
	}
	canonical, known := c.tiles[tile.ID]
	if !known {
		return false, ErrNativeEconomyUnavailable
	}
	tile = canonical
	if len(actual) == 0 {
		return true, nil
	}
	first, known := c.units[actual[0]]
	if !known {
		return false, ErrNativePhysicalOrderUnknown
	}
	if city, known := c.cities[tile.ID]; known && city.OwnerID == first.OwnerID {
		return true, nil
	}
	if runtime == nil {
		return false, ErrNativeEconomyUnavailable
	}
	if c.connectivity == nil {
		var err error
		c.connectivity, err = rules.PrepareNativeConnectivity(runtime.NativeConnectivity)
		if err != nil || c.connectivity == nil {
			return false, ErrNativeEconomyUnavailable
		}
	}
	connectivity := c.connectivity
	cell, known := connectivity.Cell(tile.Terrain, nil)
	if !known {
		return false, ErrNativeEconomyUnavailable
	}
	if err := validateSourceCellEnvironment(state, tile); err != nil {
		return false, err
	}
	baseMovement := cell.Movement
	cleared := tile.NativeEnvironment != nil && tile.NativeEnvironment.CanalTunnelCleared
	if tile.NativeEnvironment != nil {
		cell.Movement = tile.NativeEnvironment.Movement
	}
	unknownTrade := runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion && len(state.TradeRoutes) > 0 && !c.currentMovementKnownFromActualMakeBeaches
	if runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion && tile.NativeEnvironment == nil {
		return false, ErrNativeEconomyUnavailable
	}
	if unknownTrade && baseMovement&rules.NativeMoveTrade == 0 {
		cell.Movement &^= rules.NativeMoveTrade
	}
	intersection := sourceAllMovement
	movements := make([]rules.NativeMovementMask, 0, len(actual))
	for _, id := range actual {
		unit, known := c.units[id]
		if !known {
			return false, ErrNativePhysicalOrderUnknown
		}
		mobility, known := c.mobility[unit.TypeID]
		if !known || mobility == nil {
			return false, ErrNativeEconomyUnavailable
		}
		if err := rules.ValidateRuntimeUnitMobility(mobility); err != nil {
			return false, err
		}
		movement := mobility.Movement
		intersection &= movement
		movements = append(movements, movement)
	}
	canEnter := func(movement rules.NativeMovementMask, common bool) (bool, error) {
		if rules.SourceMovementMaskCanEnter(movement, rules.SourceMovementCell{Movement: cell.Movement}, common) {
			return true, nil
		}
		// These source branches require independently known current permission;
		// no legacy Domain or captured overlay fallback is admissible.
		road := false
		if movement&rules.NativeMoveLand != 0 {
			indexed := state
			indexed.Overlays = c.overlays[tile.ID]
			ids, err := sourceCurrentPermissionImprovements(indexed, runtime, connectivity, tile, cleared)
			if err != nil {
				return false, err
			}
			road = len(ids) > 0
		}
		if movement&rules.NativeMoveLand != 0 && road {
			return rules.SourceMovementMaskCanEnter(movement, rules.SourceMovementCell{Movement: cell.Movement, Road: road}, common), nil
		}
		if movement&rules.NativeMoveTrade != 0 && unknownTrade {
			return false, ErrNativeEconomyUnavailable
		}
		if movement&rules.NativeMoveShallowWater != 0 && movement&rules.NativeMoveSea == 0 && cell.Movement&rules.NativeMoveSea != 0 {
			boats, err := sourceAllBoatsDeepWater(state, runtime, first.OwnerID)
			return rules.SourceMovementMaskCanEnter(movement, rules.SourceMovementCell{Movement: cell.Movement, AllBoatsDeepWater: boats}, common), err
		}
		return false, nil
	}
	if intersection != 0 {
		return canEnter(intersection, true)
	}
	for _, movement := range movements {
		ok, err := canEnter(movement, false)
		if err != nil || !ok {
			return ok, err
		}
	}
	return true, nil
}

func sourceAllBoatsDeepWater(state State, runtime *rules.RuntimeRules, owner string) (bool, error) {
	for _, wonder := range state.Wonders {
		if wonder.OwnerID != owner || wonder.Destroyed {
			continue
		}
		nation := nationForID(&state, nationForPlayer(state, owner))
		if nation == nil {
			return false, ErrNativeEconomyUnavailable
		}
		if runtime.NativeEconomy == nil {
			asset, known := runtime.ProductionDefinition(wonder.ID)
			if !known || asset.Kind != ProductionWonder {
				return false, ErrNativeEconomyUnavailable
			}
			obsolete, err := nativeSourceWonderObsolete(state, asset.ObsoleteBy)
			if err != nil {
				return false, err
			}
			if !obsolete {
				for _, effect := range asset.Effects {
					if effect.Kind == "all_boats_deep_water" {
						return true, nil
					}
				}
			}
			continue
		}
		found := false
		for _, asset := range runtime.NativeEconomy.Wonders {
			if asset.ID != wonder.ID {
				continue
			}
			found = true
			obsolete, err := nativeSourceWonderObsolete(state, asset.ObsoleteBy)
			if err != nil {
				return false, err
			}
			if obsolete {
				break
			}
			fields, err := asset.Fields()
			if err != nil {
				return false, err
			}
			for _, field := range fields {
				if field.Key == "AllBoatsDeepWater" {
					if len(field.Values) != 0 || len(field.Fields) != 0 {
						return false, ErrNativeEconomyUnavailable
					}
					return true, nil
				}
			}
			break
		}
		if !found {
			return false, ErrNativeEconomyUnavailable
		}
	}
	return false, nil
}
