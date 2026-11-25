package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type ownedOrderTargetIndex struct {
	routeTiles   map[string]bool
	currentTiles map[string]retail.GoalDecision // actual current territorial ownership
	cities       map[string]string              // current known city -> owner, keyed by physical tile
	armies       map[string]bool                // positive current detected/owned top-level presence only
}

func prepareOwnedOrderTargets(ctx context.Context, projection visibility.Projection) (ownedOrderTargetIndex, error) {
	result := ownedOrderTargetIndex{currentTiles: make(map[string]retail.GoalDecision), cities: make(map[string]string), armies: make(map[string]bool)}
	if len(projection.Cities) > retail.MaxAnalysisGridCells || len(projection.Tiles) > retail.MaxAnalysisGridCells || len(projection.Units) > retail.MaxAnalysisGridCells {
		return ownedOrderTargetIndex{}, fmt.Errorf("native observed target input exceeds bound")
	}
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return ownedOrderTargetIndex{}, err
		}
		if tile.Stale || tile.Terrain == "" {
			continue
		}
		if !ownObservationID(tile.ID) {
			return ownedOrderTargetIndex{}, fmt.Errorf("invalid current observed order tile")
		}
		if _, duplicate := result.currentTiles[tile.ID]; duplicate {
			return ownedOrderTargetIndex{}, fmt.Errorf("duplicate current observed order tile")
		}
		ownership := retail.GoalDecision{}
		if tile.OwnerID != nil {
			ownership = retail.GoalDecision{Value: *tile.OwnerID == projection.ViewerPlayerID, Known: true}
		}
		result.currentTiles[tile.ID] = ownership
	}
	seenCities := make(map[string]bool)
	for _, city := range projection.Cities {
		if err := ctx.Err(); err != nil {
			return ownedOrderTargetIndex{}, err
		}
		if city.Stale {
			continue
		}
		if !ownObservationID(city.ID) || city.OwnerID != "" && !ownObservationID(city.OwnerID) || !ownObservationID(city.TileID) || seenCities[city.ID] {
			return ownedOrderTargetIndex{}, fmt.Errorf("invalid/duplicate current observed order city")
		}
		if _, duplicate := result.cities[city.TileID]; duplicate {
			return ownedOrderTargetIndex{}, fmt.Errorf("aliased current observed order city position")
		}
		seenCities[city.ID] = true
		result.cities[city.TileID] = city.OwnerID
	}
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return ownedOrderTargetIndex{}, err
		}
		if unit.InSpace || unit.TransportID != "" || unit.TileID == "" {
			continue
		}
		if !ownObservationID(unit.ID) || !ownObservationID(unit.TileID) || !ownObservationID(unit.OwnerID) {
			return ownedOrderTargetIndex{}, fmt.Errorf("invalid observed order army presence")
		}
		result.armies[unit.TileID] = true
	}
	if len(projection.TradeRoutes) > retail.MaxAnalysisGridCells {
		return ownedOrderTargetIndex{}, fmt.Errorf("oversized order trade roster")
	}
	for _, route := range projection.TradeRoutes {
		if err := ctx.Err(); err != nil {
			return ownedOrderTargetIndex{}, err
		}
		if len(route.PathTileIDs) == 0 {
			continue
		}
		routes, err := ObserveAnalysisRoutes(ctx, projection)
		if err != nil {
			return ownedOrderTargetIndex{}, err
		}
		result.routeTiles = map[string]bool{}
		for i, observed := range routes {
			if observed.Path == nil {
				continue
			}
			// TradeRouteData inserts the origin in GetPath but adds cell objects only after it.
			for _, tile := range projection.TradeRoutes[i].PathTileIDs[1:] {
				if err := ctx.Err(); err != nil {
					return ownedOrderTargetIndex{}, err
				}
				result.routeTiles[tile] = true
			}
		}
		break
	}
	return result, nil
}
func (index ownedOrderTargetIndex) at(tileID string) retail.OrderTargetObservation {
	facts := retail.OrderTargetObservation{}
	if _, known := index.cities[tileID]; known {
		facts.City = retail.GoalDecision{Value: true, Known: true}
	} else if _, current := index.currentTiles[tileID]; current {
		facts.City = retail.GoalDecision{Known: true}
	}
	if index.routeTiles[tileID] {
		facts.TradeRoute = retail.GoalDecision{Value: true, Known: true}
	}
	if index.armies[tileID] {
		facts.Army = retail.GoalDecision{Value: true, Known: true}
	}
	// No detections is NOT absence of hidden troops. Nor can the canonical native
	// first-unit traits be reconstructed from a sorted partial visible roster.
	// Unseen trade routes and native DB-improvement presence remain unknown.
	return facts
}

// ObserveTarget produces a fresh current-snapshot native pretest envelope, not
// ordinary target permission. Positive current objects are authorized facts;
// stale memory, hidden absences and unavailable first-unit/entry/load facts stay
// unknown. Native OwnCity/EnemyCity flags themselves only test city presence.
func (tester *OwnedOrderTester) ObserveTarget(ctx context.Context, agentID, orderID string, mode retail.ArmyOrderMode, targetTileID string) (OwnedOrderTargetFacts, error) {
	if ctx == nil {
		return OwnedOrderTargetFacts{}, fmt.Errorf("native target observation requires context")
	}
	if err := ctx.Err(); err != nil {
		return OwnedOrderTargetFacts{}, err
	}
	if tester == nil || mode > retail.OrderCargo || !ownObservationID(targetTileID) || len(targetTileID) > 4096 {
		return OwnedOrderTargetFacts{}, fmt.Errorf("invalid native target observation query")
	}
	agent, present := tester.agents[agentID]
	order, known := tester.orders[orderID]
	if !present || !known {
		return OwnedOrderTargetFacts{}, fmt.Errorf("missing/foreign own actor or unpinned order for observed target")
	}
	target, err := retail.AssessOrderTarget(ctx, order.policy.Targets, tester.targets.at(targetTileID))
	if err != nil {
		return OwnedOrderTargetFacts{}, err
	}
	current, err := retail.AssessOrderTarget(ctx, order.policy.Targets, tester.targets.at(agent.tileID))
	if err != nil {
		return OwnedOrderTargetFacts{}, err
	}
	result := OwnedOrderTargetFacts{Identity: tester.identity, Revision: tester.revision, Turn: tester.turn, AgentID: agentID, OrderID: orderID, TargetTileID: targetTileID, Mode: mode, TargetValid: target, CurrentTargetValid: current, SpecialOwnTile: tester.targets.currentTiles[targetTileID]}
	if owner, known := tester.targets.cities[targetTileID]; known && owner != "" && owner != tester.identity.PlayerID {
		result.AttackEligible = retail.GoalDecision{Value: true, Known: true}
	}
	if err := ctx.Err(); err != nil {
		return OwnedOrderTargetFacts{}, err
	}
	return result, nil
}
func (tester *OwnedOrderTester) TestObserved(ctx context.Context, agentID, orderID string, mode retail.ArmyOrderMode, targetTileID string) (OwnedOrderResult, error) {
	facts, err := tester.ObserveTarget(ctx, agentID, orderID, mode, targetTileID)
	if err != nil {
		return OwnedOrderResult{}, err
	}
	return tester.Test(ctx, facts)
}
