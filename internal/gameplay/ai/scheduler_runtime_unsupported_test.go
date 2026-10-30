package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

// Physical observed in-space membership is NOT an eligibility flag. Native
// FollowPathToTask has space branches; bounded v1 cannot certify them as BAD.
func TestSchedulerUnsupportedSpaceBodyIsUnknownNotIneligible(t *testing.T) {
	state, p := schedulerRuntimeFixture(t)
	state.Units[0].InSpace = true
	state.Units[0].ReentryTileID = "t0-2"
	state.Units[0].TileID = ""
	in := ownedRallyPassInput(t, state)
	ctx := context.Background()
	own, err := ObserveOwnedArmies(ctx, in.Projection)
	if err != nil || len(own.Agents) != 1 || !own.Agents[0].InSpace {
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
	goal, _ := p.goals.Goal("LAND")
	_, known, err := bids.bid(ctx, goal, own.Agents[0], 1890, retail.SettlementTarget{ID: "t2-2", X: 2, Y: 2, Land: true})
	if err != nil || known {
		t.Fatal("unported native space body silently removed an eligible-class resource", known, err)
	}
}
