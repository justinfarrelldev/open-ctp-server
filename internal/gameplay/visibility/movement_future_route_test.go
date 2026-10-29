package visibility

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// RobotAstar2::FindPath/CTPGoal::FollowPathToTask/RefuelAirplane produce full
// retained paths, not just currently affordable prefixes. Future step capacity
// is a forecast only: no current movement/fuel is granted or ordinary execution
// bypassed. Existing PlanForAI remains the frozen current-turn chooser.
func TestPreparedFutureAIRouteIsNotLimitedToCurrentTurnBudget(t *testing.T) {
	p := navigationFixture(5, 1)
	p.World = &WorldProjection{Width: 5, Height: 1}
	p.Units[0].Movement = 0
	p.Units[0].MaxMovement = 100
	spent := false
	p.Units[0].FirstMove = &spent
	planner := NewMovementPlanner(p)
	if _, err := planner.PlanForAI("u", "t-0004"); err == nil {
		t.Fatal("current-turn API gained future movement")
	}
	path, err := planner.PlanRouteForAI(context.Background(), "u", "t-0004")
	want := []string{"t-0001", "t-0002", "t-0003", "t-0004"}
	if err != nil || !reflect.DeepEqual(path, want) {
		t.Fatalf("full source retained route=%v %v want%v", path, err, want)
	}
	if p.Units[0].Movement != 0 || p.Units[0].FirstMove == nil || *p.Units[0].FirstMove {
		t.Fatal("forecast mutated actual current movement/first allowance")
	}
	if _, err := planner.PlanForAI("u", "t-0004"); err == nil {
		t.Fatal("future search cache granted movement to later current search")
	}
	path[0] = "mutated"
	again, err := planner.PlanRouteForAI(context.Background(), "u", "t-0004")
	if err != nil || !reflect.DeepEqual(again, want) {
		t.Fatal("future returned route aliased prepared search state")
	}
}
func TestPreparedFutureAIRouteRetainsKnowledgeAndPerMemberCapacity(t *testing.T) {
	p := navigationFixture(4, 1)
	p.World = &WorldProjection{Width: 4, Height: 1}
	p.Units[0].Movement = 0
	p.Units[0].MaxMovement = 100
	p.Tiles[1].Planning.Cost = 500
	planner := NewMovementPlanner(p)
	path, err := planner.PlanRouteForAI(context.Background(), "u", "t-0003")
	if err != nil || len(path) != 3 {
		t.Fatal("source per-turn first-step exception lost in future route")
	}
	p.Tiles[2].Planning = nil
	if _, err := NewMovementPlanner(p).PlanRouteForAI(context.Background(), "u", "t-0003"); err == nil {
		t.Fatal("future path queried hidden/unknown intermediate terrain")
	}
	p = navigationFixture(3, 1)
	p.World = &WorldProjection{Width: 3, Height: 1}
	p.Units[0].ArmyID = "army"
	member := p.Units[0]
	member.ID = "member"
	member.MaxMovement = 0
	p.Units = append(p.Units, member)
	if _, err := NewMovementPlanner(p).PlanRouteForAI(context.Background(), "u", "t-0002"); err == nil {
		t.Fatal("unknown/zero member future capacity guessed from another army member")
	}
	p = navigationFixture(3, 1)
	p.World = &WorldProjection{Width: 3, Height: 1}
	p.Units[0].Domain = engine.DomainAir
	p.Units[0].Movement = 0
	p.Units[0].MaxMovement = 100
	for index := range p.Tiles {
		p.Tiles[index].Planning.Cost = 10000
	}
	path, err = NewMovementPlanner(p).PlanRouteForAI(context.Background(), "u", "t-0002")
	if err != nil || len(path) != 2 {
		t.Fatal("native fixed air steps were replaced by terrain charges")
	}
}
func TestPreparedFutureAIRouteRequiresSupportedPinsAndCancellation(t *testing.T) {
	p := navigationFixture(3, 1)
	p.World = &WorldProjection{Width: 3, Height: 1}
	planner := NewMovementPlanner(p)
	if _, err := planner.PlanRouteForAI(nil, "u", "t-0002"); err == nil {
		t.Fatal("nil future route context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := planner.PlanRouteForAI(ctx, "u", "t-0002"); !errors.Is(err, context.Canceled) {
		t.Fatal("future path cancellation ignored")
	}
	p.Rules.Movement.RetailMovementVersion = 0
	if _, err := NewMovementPlanner(p).PlanRouteForAI(context.Background(), "u", "t-0002"); err == nil {
		t.Fatal("legacy current-budget pin silently acquired native future path semantics")
	}
}
