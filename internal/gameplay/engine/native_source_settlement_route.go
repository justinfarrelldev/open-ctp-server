package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceSettlementGoalKind(targets retail.GoalTargetType) bool {
	return targets == retail.GoalTargetSettleLand || targets == retail.GoalTargetSettleSea
}

func nativeSourceSettlementCapability(unit *rules.RuntimeNativeUnitSettlement, targets retail.GoalTargetType) bool {
	return unit != nil && (targets == retail.GoalTargetSettleLand && unit.Land || targets == retail.GoalTargetSettleSea && unit.Water)
}

func nativeSourceSettlementAgentCanBid(squad retail.AllocationSquad, class retail.Class) bool {
	if len(squad.Agents) != 1 {
		return false
	}
	agent := squad.Agents[0]
	return !agent.Dead && agent.Executable && agent.Class&class == class
}

// A settlement task may approach a neutral site over a fully observed route.
// Exploration's best-effort unknown frontier is not a founding route. The
// admitted ordinary movement body still rechecks the actual next cell.
func nativeSourceSettlementRoute(ctx context.Context, route *preparedMovementRoute, target Tile) (Tile, bool, error) {
	if err := ctx.Err(); err != nil {
		return Tile{}, false, err
	}
	if route == nil || target.ID == "" || target.OwnerID != "" || !route.visible[target.ID] || target.X != route.order.TargetX || target.Y != route.order.TargetY || len(route.group.movers) != 1 {
		return Tile{}, false, nil
	}
	if !nativeObservedFoundingSite(route.state, route.visible, route.order.PlayerID, target) {
		return Tile{}, false, nil
	}
	candidate := *route
	candidate.avoidForeignTerritory = true
	step, ok := candidate.search()
	if !ok || len(candidate.path) == 0 || candidate.path[len(candidate.path)-1] != target.ID {
		return Tile{}, false, nil
	}
	for _, id := range candidate.path {
		if err := ctx.Err(); err != nil {
			return Tile{}, false, err
		}
		i, known := route.spatial.byID[id]
		if !known || !route.visible[id] || (route.state.Tiles[i].OwnerID != "" && route.state.Tiles[i].OwnerID != route.order.PlayerID) {
			return Tile{}, false, nil
		}
	}
	admitted, err := nativeExploreStepAllowed(route.state, route.runtime, *route.group.movers[0], step)
	return step, admitted, err
}

func nativeObservedFoundingSite(state State, visible map[string]bool, actor string, target Tile) bool {
	var centers []Tile
	for _, city := range state.Cities {
		if city.OwnerID == actor || visible[city.TileID] {
			if tile, known := tileByID(state, city.TileID); known {
				centers = append(centers, tile)
			}
		}
	}
	return CitySiteAvailable(target, centers, state.Topology)
}

func nativeSourceSettlementPosition(state State, goal NativeSourceGoal) (Tile, bool) {
	for i := range state.Tiles {
		tile := &state.Tiles[i]
		if tile.X == goal.X && tile.Y == goal.Y {
			return *tile, true
		}
	}
	return Tile{}, false
}

func nativeSourceSettlementApproach(ctx context.Context, state State, unit Unit, army Army, target Tile, runtime *rules.RuntimeRules) (Tile, bool, error) {
	order := MovementOrder{PlayerID: unit.OwnerID, UnitID: unit.ID, ArmyID: army.ID, UnitIDs: []string{unit.ID}, TileID: unit.TileID, TargetX: target.X, TargetY: target.Y}
	route, known := prepareMovementRoute(state, order, runtime, nil)
	if !known {
		return Tile{}, false, nil
	}
	return nativeSourceSettlementRoute(ctx, route, target)
}
