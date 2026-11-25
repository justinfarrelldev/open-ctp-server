package ai

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// ObserveAnalysisRoutes admits only the existing viewer DTO. Public route
// visibility does not grant private value or route path intelligence. Missing
// path/amount/pirate position remain unknown instead of querying canonical data.
func ObserveAnalysisRoutes(ctx context.Context, projection visibility.Projection) ([]retail.AnalysisTradeRoute, error) {
	if ctx == nil {
		return nil, fmt.Errorf("route producer requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(projection.ViewerPlayerID) == "" || projection.World == nil || projection.World.Width <= 0 || projection.World.Height <= 0 || len(projection.Tiles) > retail.MaxAnalysisGridCells || len(projection.Cities) > retail.MaxAnalysisGridCells || len(projection.Units) > retail.MaxAnalysisGridCells || len(projection.TradeRoutes) > retail.MaxAnalysisGridCells {
		return nil, fmt.Errorf("observed route projection is incomplete/oversized")
	}
	cities := make(map[string]visibility.CityProjection, len(projection.Cities))
	for _, city := range projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.ID == "" || city.OwnerID == "" {
			return nil, fmt.Errorf("invalid observed route city")
		}
		if _, exists := cities[city.ID]; exists {
			return nil, fmt.Errorf("duplicate observed route city")
		}
		cities[city.ID] = city
	}
	tiles := make(map[string]visibility.TileProjection, len(projection.Tiles))
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if tile.ID == "" {
			return nil, fmt.Errorf("invalid observed route tile")
		}
		if _, exists := tiles[tile.ID]; exists {
			return nil, fmt.Errorf("duplicate observed route tile")
		}
		tiles[tile.ID] = tile
	}
	armies := make(map[string]visibility.UnitProjection)
	unitIDs := make(map[string]bool, len(projection.Units))
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if unit.ID == "" || unit.OwnerID == "" || unitIDs[unit.ID] {
			return nil, fmt.Errorf("invalid/duplicate observed route unit")
		}
		unitIDs[unit.ID] = true
		if unit.ArmyID == "" {
			continue
		}
		if previous, exists := armies[unit.ArmyID]; exists && (previous.OwnerID != unit.OwnerID || previous.TileID != unit.TileID) {
			return nil, fmt.Errorf("contradictory observed pirate army")
		}
		armies[unit.ArmyID] = unit
	}
	ids := make(map[string]bool, len(projection.TradeRoutes))
	result := make([]retail.AnalysisTradeRoute, 0, len(projection.TradeRoutes))
	remainingPathCells := retail.MaxAnalysisGridCells
	for _, route := range projection.TradeRoutes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		source, sourceOK := cities[route.SourceCityID]
		destination, destinationOK := cities[route.DestinationCityID]
		if strings.TrimSpace(route.ID) == "" || ids[route.ID] || !sourceOK || !destinationOK || source.Stale || destination.Stale || source.ID == destination.ID {
			return nil, fmt.Errorf("observed route endpoints are unavailable/currently stale")
		}
		ids[route.ID] = true
		observed := retail.AnalysisTradeRoute{ID: route.ID, OwnerID: source.OwnerID, PiracyKnown: route.PiratingArmyID == ""}
		participant := source.OwnerID == projection.ViewerPlayerID || destination.OwnerID == projection.ViewerPlayerID
		if route.Gold != nil && participant {
			if *route.Gold < 0 || *route.Gold > math.MaxInt32 {
				return nil, fmt.Errorf("invalid observed route amount")
			}
			value := int64(*route.Gold)
			observed.Value = &value
		}
		// Require complete currently visible endpoint-to-endpoint geography. No
		// canonical routing or straight-line fallback is available here.
		if ids := route.PathTileIDs; ids != nil && participant {
			if len(ids) < 2 || len(ids) > remainingPathCells || ids[0] != source.TileID || ids[len(ids)-1] != destination.TileID {
				return nil, fmt.Errorf("invalid observed route path")
			}
			remainingPathCells -= len(ids)
			path := make([][2]int, 0, len(ids))
			for _, id := range ids {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				t, ok := tiles[id]
				x, xok := observerCoordinate(t.X, projection.World.MinX, projection.World.Width)
				y, yok := observerCoordinate(t.Y, projection.World.MinY, projection.World.Height)
				if !ok || t.Stale || t.Observed != projection.Turn || !xok || !yok {
					return nil, fmt.Errorf("non-current observed route path")
				}
				path = append(path, [2]int{x, y})
			}
			observed.Path = &path
		}
		if route.PiratingArmyID != "" {
			if army, visible := armies[route.PiratingArmyID]; visible {
				tile, known := tiles[army.TileID]
				point, err := observedUnitPoint(projection, army, tile, known)
				if err != nil {
					return nil, err
				}
				x, y := point[0], point[1]
				observed.PiracyKnown = true
				observed.Pirate = &retail.AnalysisPirate{PlayerID: army.OwnerID, X: x, Y: y}
			}
		}
		result = append(result, observed)
	}
	return result, nil
}
