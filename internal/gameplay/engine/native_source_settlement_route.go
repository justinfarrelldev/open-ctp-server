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
	return nativeSourceObservedGoalRoute(ctx, route, target)
}

// A distant objective must have a complete currently observed route, not a
// frontier prefix toward an unknown endpoint. Return just the affordable step.
func nativeSourceObservedGoalRoute(ctx context.Context, route *preparedMovementRoute, target Tile) (Tile, bool, error) {
	if err := ctx.Err(); err != nil {
		return Tile{}, false, err
	}
	if route == nil || target.ID == "" || !route.visible[target.ID] || target.X != route.order.TargetX || target.Y != route.order.TargetY || len(route.group.movers) != 1 {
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
	if !visible[target.ID] || target.OwnerID != "" {
		return false
	}
	for _, unit := range state.Units {
		if unit.TileID == target.ID && nativeSettlementOccupantBlocks(state, visible, actor, unit) {
			return false
		}
	}
	var centers []Tile
	for _, city := range state.Cities {
		if observedPhysicalCity(state, actor, visible, city) {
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

// Recheck the matched singleton and site against the current actor frame. The
// retained goal and bid identify the task; neither is today's order permission.
func nativeSourceSettlementTask(ctx context.Context, state State, actor string, goal NativeSourceGoal, army Army, taskID string, r *rules.RuntimeRules) (*NativeSourceMatchingTask, error) {
	task, err := nativeSourceSettlementOffer(ctx, state, actor, goal, army, taskID, r)
	if err == nil && task == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	return task, err
}

// A disclosed invalidated site or unavailable approach releases a batch offer.
// Missing ownership, visibility or source facts are not negative outcomes.
func nativeSourceSettlementOffer(ctx context.Context, state State, actor string, goal NativeSourceGoal, army Army, taskID string, r *rules.RuntimeRules) (*NativeSourceMatchingTask, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || goal.Evaluation == nil || goal.Evaluation.Settlement == nil || army.OwnerID != actor || len(army.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(army) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	unit, ok := unitByID(state, army.UnitIDs[0])
	if !ok || unit.OwnerID != actor || !foundingUnitEligiblePrepared(&state, *unit, r, &army) || !validNativeUnitMovement(unit.NativeMovement) || unit.NativeMovement.Current <= 0 || unit.FirstMove == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	target, known := nativeSourceSettlementPosition(state, goal)
	sight := MovementSight(state, actor, true)
	if !known || !sight[target.ID] {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if !nativeObservedFoundingSite(state, sight, actor, target) {
		return nil, nil
	}
	definition, known := r.Unit(unit.TypeID)
	water := goal.Evaluation.Settlement.Facts.TargetWater
	land, knownDomain := nativeSettlementTerrainDomain(effectiveTerrainAtTile(state, target), r)
	targets := retail.GoalTargetSettleLand
	if water {
		targets = retail.GoalTargetSettleSea
	}
	if !known || !knownDomain || land == water || !nativeSourceSettlementCapability(definition.NativeSettlement, targets) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	task := &NativeSourceMatchingTask{TaskID: taskID, GoalID: nativeSourceGoalAllocationID(goal), GoalTypeID: goal.TypeID, UnitID: unit.ID}
	if unit.TileID != target.ID {
		step, ready, err := nativeSourceSettlementApproach(ctx, state, *unit, army, target, r)
		if err != nil {
			return nil, err
		}
		if !ready {
			return nil, nil
		}
		task.OrderID, task.NextTileID, task.ApproachSettlement = "ORDER_MOVE", step.ID, true
	} else {
		if !*unit.FirstMove {
			if err := validateNativeExecutingArmyReadiness(&state, unit, r); err != nil {
				return nil, err
			}
		}
		task.OrderID, task.CityName = "ORDER_SETTLE", defaultCityName(state, actor, r)
	}
	return task, nil
}
