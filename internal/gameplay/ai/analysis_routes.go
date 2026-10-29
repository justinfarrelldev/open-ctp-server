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
	type armyPosition struct{ ownerID, tileID string }
	armies := make(map[string]armyPosition)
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
		position := armyPosition{unit.OwnerID, unit.TileID}
		if previous, exists := armies[unit.ArmyID]; exists && previous != position {
			return nil, fmt.Errorf("contradictory observed pirate army")
		}
		armies[unit.ArmyID] = position
	}
	ids := make(map[string]bool, len(projection.TradeRoutes))
	result := make([]retail.AnalysisTradeRoute, 0, len(projection.TradeRoutes))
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
		if route.Gold != nil && (source.OwnerID == projection.ViewerPlayerID || destination.OwnerID == projection.ViewerPlayerID) {
			if *route.Gold < 0 || *route.Gold > math.MaxInt32 {
				return nil, fmt.Errorf("invalid observed route amount")
			}
			value := int64(*route.Gold)
			observed.Value = &value
		}
		// This DTO intentionally does not contain path geography. Never infer it
		// from hidden terrain or silently substitute a guessed straight-line path.
		if route.PiratingArmyID != "" {
			if army, visible := armies[route.PiratingArmyID]; visible {
				tile, known := tiles[army.tileID]
				if !known {
					return nil, fmt.Errorf("visible pirate position is missing")
				}
				x, xok := observerCoordinate(tile.X, projection.World.MinX, projection.World.Width)
				y, yok := observerCoordinate(tile.Y, projection.World.MinY, projection.World.Height)
				if !xok || !yok {
					return nil, fmt.Errorf("visible pirate is outside public geometry")
				}
				observed.PiracyKnown = true
				observed.Pirate = &retail.AnalysisPirate{PlayerID: army.ownerID, X: x, Y: y}
			}
		}
		result = append(result, observed)
	}
	return result, nil
}
