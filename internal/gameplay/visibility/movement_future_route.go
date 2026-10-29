package visibility

import (
	"context"
	"errors"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const MaxFutureRouteCells = 1 << 20
const MaxFutureRouteWork = 1 << 25

// PlanRouteForAI forecasts a FULL retained route through viewer-authorized
// cells, without limiting it to current-turn movement. Every edge must fit the
// stack's actual future per-turn capacity/first-step rule. This neither grants
// current movement/fuel nor certifies an ordinary command; fuel/path execution
// must be separately checked. Existing Plan/PlanForAI semantics stay unchanged.
func (p *MovementPlanner) PlanRouteForAI(ctx context.Context, unitID, targetTileID string) ([]string, error) {
	return p.search(ctx, unitID, targetTileID, false, true)
}
func (p *MovementPlanner) validateFutureGeometry(ctx context.Context) error {
	if p.futureGeometryReady {
		return ctx.Err()
	}
	world := p.projection.World
	if world == nil || world.Width <= 0 || world.Height <= 0 || world.Width > MaxFutureRouteCells/world.Height || len(p.projection.Tiles) > MaxFutureRouteCells || len(p.projection.Units) > MaxFutureRouteCells || len(p.projection.Cities) > MaxFutureRouteCells || p.projection.Rules == nil || p.projection.Rules.Movement == nil || p.projection.Rules.Movement.RetailMovementVersion != 1 {
		return errors.New("future route requires bounded public geometry/native movement pin")
	}
	for _, tile := range p.projection.Tiles {
		if err := ctx.Err(); err != nil {
			return err
		}
		if tile.X < world.MinX || tile.Y < world.MinY || uint(tile.X)-uint(world.MinX) >= uint(world.Width) || uint(tile.Y)-uint(world.MinY) >= uint(world.Height) || tile.Planning != nil && (tile.Planning.Cost < 1 || int64(tile.Planning.Cost) > math.MaxInt32) {
			return errors.New("invalid future route public coordinate/cost")
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.futureGeometryReady = true
	return nil
}
func validateFutureMembers(ctx context.Context, members []UnitProjection) error {
	if len(members) == 0 || len(members) > 12 {
		return errors.New("future route requires a supported owned stack")
	}
	maximum := int(^uint(0)>>1) / 100
	for _, member := range members {
		if err := ctx.Err(); err != nil {
			return err
		}
		if member.MaxMovement <= 0 || int64(member.MaxMovement) > math.MaxInt32 || member.MaxMovement > maximum {
			return errors.New("unknown/invalid future member movement capacity")
		}
	}
	return nil
}
func (m *movementMover) prepareFutureStep(p *MovementPlanner, to TileProjection) bool {
	fresh := true
	for index, member := range m.members {
		if _, ok := engine.MovementRemaining(member.MaxMovement, projectedStepCost(p.projection, member, to.Planning.Cost), &fresh); !ok {
			return false
		}
		m.scratch[index] = 0
	}
	return len(m.members) > 0
}
