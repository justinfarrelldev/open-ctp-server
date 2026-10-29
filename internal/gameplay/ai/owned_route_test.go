package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func ownedRouteFixture() visibility.Projection {
	p := ownCapabilityFixture()
	p.World = &visibility.WorldProjection{Width: 4, Height: 1}
	p.Rules.Movement = &rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1}
	spent := false
	for index := range p.Units {
		p.Units[index].Domain = engine.DomainAir
		p.Units[index].TileID = "t0"
		p.Units[index].Movement = 100
		p.Units[index].MaxMovement = 300
		p.Units[index].FirstMove = &spent
		p.Units[index].Fuel = &visibility.UnitFuelProjection{Remaining: 400, Maximum: 500}
		p.Rules.Units[index].Domain = engine.DomainAir
		p.Rules.Units[index].Movement = 300
		p.Rules.Units[index].MaxFuel = 500
		p.Rules.Units[index].Mobility.Movement = rules.NativeMoveAir
	}
	for index, id := range []string{"t0", "t1", "t2", "t3"} {
		p.Tiles = append(p.Tiles, visibility.TileProjection{ID: id, X: index, Planning: &visibility.TilePlanning{Cost: 100, Domains: []string{engine.DomainAir}, Accessible: true}})
	}
	return p
}

// CTPGoal::FollowPathToTask/GotoGoalTaskSolution use full paths but normal
// execution spends current allowances/fuel. This adapter emits ONLY an exact
// current affordable prefix command, not a canonical bypass or future grant.
func TestOwnedRoutePlansOrdinaryCurrentPrefixOfFuelSafeFullRoute(t *testing.T) {
	p := ownedRouteFixture()
	planner, err := NewOwnedRoutePlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := planner.Plan(context.Background(), "army:stack", "t3")
	if err != nil || !decision.Known || decision.Status != retail.TaskInProgress || decision.Command == nil || decision.Command.Type != engine.CommandMoveUnit || decision.Arrives || !reflect.DeepEqual(decision.Path, []string{"t1", "t2", "t3"}) {
		t.Fatalf("owned route action=%+v %v", decision, err)
	}
	var payload struct {
		UnitID string   `json:"unit_id"`
		Path   []string `json:"path"`
	}
	if err := json.Unmarshal(decision.Command.Payload, &payload); err != nil || payload.UnitID != "a" || !reflect.DeepEqual(payload.Path, []string{"t1"}) {
		t.Fatal("ordinary movement payload exceeded actual current per-member budget")
	}
	p.Units[0].Movement = 0
	p.Units[0].Fuel.Remaining = 0
	p.Tiles[1].Planning.Cost = 9999
	again, err := planner.Plan(context.Background(), "army:stack", "t3")
	if err != nil || again.Command == nil || !reflect.DeepEqual(again.Command.Payload, decision.Command.Payload) {
		t.Fatal("caller mutated prepared current route/fuel context")
	}
}
func TestOwnedRouteDoesNotSpendUnknownFuelOrMoveUnreadyForeignCargo(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*visibility.Projection)
		known  bool
		status retail.TaskStatus
	}{
		{"already moved", func(p *visibility.Projection) { p.Units[0].Movement = 0 }, true, retail.TaskAlreadyMoved},
		{"full route fuel deficit", func(p *visibility.Projection) { p.Units[1].Fuel.Remaining = 200 }, true, retail.TaskFailed},
		{"legacy current fuel missing", func(p *visibility.Projection) { p.Units[1].Fuel = nil }, false, ""},
		{"unknown target", func(p *visibility.Projection) { p.Tiles = p.Tiles[:3] }, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ownedRouteFixture()
			tc.change(&p)
			planner, err := NewOwnedRoutePlanner(context.Background(), p)
			if err != nil {
				t.Fatal(err)
			}
			decision, err := planner.Plan(context.Background(), "army:stack", "t3")
			if err != nil || decision.Known != tc.known || decision.Status != tc.status || decision.Command != nil {
				t.Fatalf("unsupported/unsafe current move=%+v %v", decision, err)
			}
		})
	}
	planner, err := NewOwnedRoutePlanner(context.Background(), ownedRouteFixture())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := planner.Plan(context.Background(), "unit:foreign", "t3"); err == nil {
		t.Fatal("foreign/nonschedulable resource acquired an owned movement command")
	}
	done, err := planner.Plan(context.Background(), "army:stack", "t0")
	if err != nil || !done.Known || done.Status != retail.TaskComplete || done.Command != nil {
		t.Fatal("already-arrived source task submitted a bookkeeping move")
	}
}
