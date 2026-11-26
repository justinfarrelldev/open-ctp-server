package visibility

import (
	"context"
	"errors"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// ProjectRouteNavigation uses exactly the full viewer projection's sight,
// detected occupancy, source movement facts and pinned public rules. It prepares
// no economic forecasts, diplomatic observations or legal-action catalog. Neither
// the result nor its optional source roster grants command/factory authority.
func ProjectRouteNavigation(ctx context.Context, state engine.State, viewer string) (Projection, error) {
	if ctx == nil {
		return Projection{}, errors.New("navigation requires context")
	}
	if err := ctx.Err(); err != nil {
		return Projection{}, err
	}
	if viewer == "" {
		return Projection{}, errors.New("navigation viewer required")
	}
	if len(state.Tiles) > MaxFutureRouteCells || len(state.Units) > MaxFutureRouteCells || len(state.Cities) > MaxFutureRouteCells {
		return Projection{}, errors.New("route preview exceeds snapshot bound")
	}
	if err := engine.ValidateState(state); err != nil {
		return Projection{}, err
	}
	known := false
	for _, player := range state.Players {
		known = known || player.ID == viewer
	}
	if !known {
		return Projection{}, errors.New("navigation viewer unavailable")
	}
	inspector, err := engine.NewInspectorContext(ctx, state)
	if err != nil {
		return Projection{}, err
	}
	visible, rows := engine.ObserverTileRows(state, viewer, nil)
	var preparedRules projectionRules
	planning, err := planningTiles(state, viewer, visible, rows, inspector, &preparedRules)
	if err != nil {
		return Projection{}, err
	}
	result := Projection{ViewerPlayerID: viewer, Revision: state.Revision, Turn: state.Phase.Turn, Rules: rulesProjection(state, &preparedRules), World: worldProjection(state), PlanningStatus: planningStatus(state, viewer), TurnContext: turnContext(state)}
	if state.NativePhysicalOrder != nil {
		result.NativePhysicalOrder, err = inspector.OwnNativePhysicalOrder(viewer)
		if err != nil {
			return Projection{}, err
		}
	}
	for i, n := range rows {
		tile := state.Tiles[n]
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return Projection{}, err
			}
		}
		result.Tiles = append(result.Tiles, TileProjection{ID: tile.ID, X: tile.X, Y: tile.Y, Planning: planning[tile.ID]})
	}
	for i, unit := range state.Units {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return Projection{}, err
			}
		}
		if !unitVisibleToPlayer(state, viewer, visible, unit) {
			continue
		}
		projected := UnitProjection{ID: unit.ID, TypeID: unit.TypeID, OwnerID: unit.OwnerID, TileID: unit.TileID, ArmyID: unit.ArmyID, TransportID: unit.TransportID}
		if unit.OwnerID == viewer {
			projected.Domain = unit.Domain
			projected.Movement = unit.Movement
			projected.MaxMovement = unit.MaxMovement
			projected.Health, projected.MaxHealth = unit.Health, unit.MaxHealth
			if unit.NativeHealth != nil {
				projected.NativeHealth = &engine.NativeUnitHealth{Version: unit.NativeHealth.Version, Current: unit.NativeHealth.Current}
			}
			projected.ExactHealth = copyValue(unit.ExactHealth)
			projected.InSpace = unit.InSpace
			projected.NativeTransit = engine.CloneNativeUnitTransit(unit.NativeTransit)
			projected.NativeMovement = engine.CloneNativeUnitMovement(unit.NativeMovement)
			if unit.FirstMove != nil {
				first := *unit.FirstMove
				projected.FirstMove = &first
			}
			if unit.MaxFuel > 0 {
				projected.Fuel = &UnitFuelProjection{Remaining: unit.Fuel, Maximum: unit.MaxFuel}
			}
			projected.Effects = append([]engine.Effect(nil), unit.Effects...)
		}
		result.Units = append(result.Units, projected)
	}
	result.routeSourceRefuel, result.routeUnknownSourceRefuel, err = inspector.ObservedSourceRefuel(ctx, viewer, visible)
	if err != nil {
		return Projection{}, err
	}
	result.routeRefuel = make(map[string]bool)
	for _, city := range state.Cities {
		if visible[city.TileID] {
			result.Cities = append(result.Cities, CityProjection{ID: city.ID, OwnerID: city.OwnerID, TileID: city.TileID})
			if city.OwnerID == viewer {
				result.routeRefuel[city.TileID] = true
			}
		}
	}
	for i, overlay := range state.Overlays {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return Projection{}, err
			}
		}
		if visible[overlay.TileID] && engine.LegacyAirportCanRefuel(overlay, viewer) {
			result.routeRefuel[overlay.TileID] = true
		}
	}
	sort.Slice(result.Tiles, func(i, j int) bool { return result.Tiles[i].ID < result.Tiles[j].ID })
	sort.Slice(result.Units, func(i, j int) bool { return result.Units[i].ID < result.Units[j].ID })
	sort.Slice(result.Cities, func(i, j int) bool { return result.Cities[i].ID < result.Cities[j].ID })
	if err := ctx.Err(); err != nil {
		return Projection{}, err
	}
	return result, nil
}
