package visibility

import (
	"context"
	"testing"
)

type futureRouteCountContext struct {
	context.Context
	checks int
}

func (c *futureRouteCountContext) Err() error { c.checks++; return c.Context.Err() }
func TestPreparedFutureRouteWarmQueryDoesNotReadmitWholeMap(t *testing.T) {
	p := navigationFixture(1000, 1)
	p.World = &WorldProjection{Width: 1000, Height: 1}
	planner := NewMovementPlanner(p)
	if _, err := planner.PlanRouteForAI(context.Background(), "u", "t-0001"); err != nil {
		t.Fatal(err)
	}
	ctx := &futureRouteCountContext{Context: context.Background()}
	path, err := planner.PlanRouteForAI(ctx, "u", "t-0001")
	if err != nil || len(path) != 1 || ctx.checks > 64 {
		t.Fatalf("warm nearby future route rescanned1000 immutable public cells: checks%d path%v err%v", ctx.checks, path, err)
	}
}
func TestPreparedFutureRouteAtOriginNeedsNoInventedFutureCapacity(t *testing.T) {
	p := navigationFixture(2, 1)
	p.World = &WorldProjection{Width: 2, Height: 1}
	p.Units[0].MaxMovement = 0
	p.Units[0].Movement = 0
	path, err := NewMovementPlanner(p).PlanRouteForAI(context.Background(), "u", "t-0000")
	if err != nil || len(path) != 0 {
		t.Fatal("zero-distance source route demanded an irrelevant missing movement capacity")
	}
}
