package ai

import (
	"context"
	"fmt"
	"runtime"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestSchedulerWarmBidsReuseObservedCoordinateAndOwnedUnitIndexes(t *testing.T) {
	base, p, _ := schedulerRuntimeBirth(t)
	ctx := context.Background()
	g, _ := p.goals.Goal("LAND")
	measure := func(width int) uint64 {
		in := base
		world := *base.Projection.World
		world.Width = width
		in.Projection.World = &world
		in.Projection.Tiles = append(in.Projection.Tiles[:0:0], base.Projection.Tiles...)
		template := base.Projection.Tiles[0]
		for x := 9; x < width; x++ {
			for y := 0; y < 5; y++ {
				tile := template
				tile.ID = fmt.Sprintf("extra-%d-%d", x, y)
				tile.X, tile.Y = x, y
				in.Projection.Tiles = append(in.Projection.Tiles, tile)
			}
		}
		own, err := ObserveOwnedArmies(ctx, in.Projection)
		if err != nil || len(own.Agents) != 1 {
			t.Fatal(err)
		}
		route, err := NewOwnedGoalMovementPlanner(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		tester, err := NewOwnedOrderTester(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		bids, err := prepareSettlementSchedulerBids(ctx, in, p, route, tester)
		if err != nil {
			t.Fatal(err)
		}
		query := func() {
			_, known, err := bids.bid(ctx, g, own.Agents[0], 1890, retail.SettlementTarget{ID: "t2-2", X: 2, Y: 2, Land: true})
			if err != nil || !known {
				t.Fatal("source bid unavailable", err)
			}
		}
		query()
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for i := 0; i < 10; i++ {
			query()
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	small, large := measure(9), measure(1000)
	t.Logf("ten warm bids allocated small=%d large=%d", small, large)
	if large > small+128*1024 {
		t.Fatalf("ten warm bids rebuilt observed map indexes: small%d large%d", small, large)
	}
}
