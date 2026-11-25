package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

type schedulerBidUnit struct {
	movement int
	settler  bool
}
type settlementSchedulerBids struct {
	policy    *SettlementRuntimePolicy
	route     *OwnedGoalMovementPlanner
	tester    *OwnedOrderTester
	grid      retail.AnalysisGridConfig
	points    map[string][2]int
	units     map[string]schedulerBidUnit
	input     ControllerInput
	transport *schedulerTransportPlanner
}

func prepareSettlementSchedulerBids(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, route *OwnedGoalMovementPlanner, tester *OwnedOrderTester) (*settlementSchedulerBids, error) {
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return nil, err
	}
	if p == nil || route == nil || tester == nil {
		return nil, fmt.Errorf("settlement bid requires prepared native policy/route/tester")
	}
	f := &settlementSchedulerBids{input: in, policy: p, route: route, tester: tester, grid: rGrid(in), points: make(map[string][2]int, len(in.Projection.Tiles)), units: make(map[string]schedulerBidUnit)}
	for _, tile := range in.Projection.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		x, xok := observerCoordinate(tile.X, in.Projection.World.MinX, f.grid.Width)
		y, yok := observerCoordinate(tile.Y, in.Projection.World.MinY, f.grid.Height)
		if !xok || !yok {
			return nil, fmt.Errorf("invalid bid geometry")
		}
		if _, dup := f.points[tile.ID]; dup {
			return nil, fmt.Errorf("duplicate bid tile")
		}
		f.points[tile.ID] = [2]int{x, y}
	}
	for _, unit := range in.Projection.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if unit.OwnerID != in.Projection.ViewerPlayerID {
			continue
		}
		if _, dup := f.units[unit.ID]; dup {
			return nil, fmt.Errorf("duplicate bid member")
		}
		u := schedulerBidUnit{movement: unit.Movement}
		for _, effect := range unit.Effects {
			u.settler = u.settler || effect.Kind == engine.EffectSettler
		}
		f.units[unit.ID] = u
	}
	return f, nil
}
func (f *settlementSchedulerBids) bid(ctx context.Context, g OriginalGoalPolicy, a OwnedArmyAgent, raw retail.Utility, site retail.SettlementTarget) (retail.Utility, bool, error) {
	if err := ctx.Err(); err != nil {
		return retail.BadUtility, false, err
	}
	if a.Agent.Class&g.RequiredClass != g.RequiredClass {
		return retail.BadUtility, true, nil
	}
	if a.InSpace {
		return retail.BadUtility, false, nil
	}
	// This version maps SettleOrder only for an actual independent top-level
	// settler. Cargo/group/transport bodies remain explicitly unsupported.
	if a.Kind != "unit" || len(a.UnitIDs) != 1 || len(a.CargoIDs) != 0 {
		return retail.BadUtility, false, nil
	}
	unit, known := f.units[a.UnitIDs[0]]
	if !known {
		return retail.BadUtility, false, nil
	}
	if !unit.settler {
		return retail.BadUtility, true, nil
	}
	order, err := f.tester.TestObserved(ctx, a.Agent.ID, g.Order.ID, retail.OrderArmy, site.ID)
	if err != nil {
		return retail.BadUtility, false, err
	}
	proof := order.BidPredicate()
	if proof == nil {
		return retail.BadUtility, false, nil
	}
	if !*proof {
		return retail.BadUtility, true, nil
	}
	move, err := f.route.Plan(ctx, a.Agent.ID, site.ID, nil)
	if err != nil {
		return retail.BadUtility, false, err
	}
	if !move.Known {
		return retail.BadUtility, false, nil
	}
	if move.Status == retail.TaskFailed {
		eligible, err := f.canBidForCoastalTransport(ctx, g, a.Agent.ID, site.ID, move)
		if err != nil || !eligible {
			return retail.BadUtility, err == nil, err
		}
	}
	origin, known := f.points[a.TileID]
	if !known {
		return retail.BadUtility, false, nil
	}
	// A complete ground route or an observed feasible transport tender may bid;
	// neither qualifies hidden geography or issues a movement body.
	weights := retail.BidWeights{DistanceModifier: f.policy.distance, Obsolete: g.ObsoleteArmyBonus, Trespassing: g.TrespassingArmyBonus}
	if weights.Obsolete != 0 || weights.Trespassing != 0 {
		return retail.BadUtility, false, nil
	}
	value, err := retail.MatchingValue(raw, weights, retail.BidFacts{PretestPassed: true, IncursionAllowed: true, SquaredDistance: schedulerSquared(f.grid, origin, [2]int{site.X, site.Y}), MinimumMovement: float64(unit.movement)})
	return value, err == nil, err
}
