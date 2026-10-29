package ai

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func TestOwnedRouteMissingFutureCapacityDoesNotBecomeKnownTaskFailure(t *testing.T) {
	p := ownedRouteFixture()
	p.Units[0].MaxMovement = 0
	planner, err := NewOwnedRoutePlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := planner.Plan(context.Background(), "army:stack", "t3")
	if err != nil || decision.Known || decision.Command != nil {
		t.Fatal("missing legacy per-member future capacity became known failure rather than unavailable intelligence")
	}
}

type ownedRouteCancelContext struct {
	context.Context
	cancel context.CancelFunc
}

func (c *ownedRouteCancelContext) Err() error { before := c.Context.Err(); c.cancel(); return before }
func TestOwnedRouteEarlyCompletionDoesNotEscapeCanceledTask(t *testing.T) {
	planner, err := NewOwnedRoutePlanner(context.Background(), ownedRouteFixture())
	if err != nil {
		t.Fatal(err)
	}
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &ownedRouteCancelContext{Context: base, cancel: cancel}
	if _, err := planner.Plan(ctx, "army:stack", "t0"); !errors.Is(err, context.Canceled) {
		t.Fatal("early source already-at-target result escaped pending cancellation")
	}
}

func TestOwnedRouteCannotRepeatAcceptedQueuedOrClosedPlanningActions(t *testing.T) {
	for _, status := range []string{visibility.PlanningStatusQueued, visibility.PlanningStatusClosed} {
		p := ownedRouteFixture()
		p.PlanningStatus = status
		planner, err := NewOwnedRoutePlanner(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		decision, err := planner.Plan(context.Background(), "army:stack", "t3")
		if err != nil || !decision.Known || decision.Status != retail.TaskAlreadyMoved || decision.Command != nil {
			t.Fatal("unresolved accepted/closed planning snapshot emitted another source movement action")
		}
	}
}

func TestOwnedRouteCancellationAndKnownIndependentFuelDeficit(t *testing.T) {
	p := ownedRouteFixture()
	p.Units[0].Fuel = nil
	p.Units[1].Fuel.Remaining = 100
	planner, err := NewOwnedRoutePlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := planner.Plan(context.Background(), "army:stack", "t3")
	if err != nil || !decision.Known || decision.Command != nil {
		t.Fatal("known other-member whole-route fuel deficit lost behind irrelevant missing fuel")
	}
	if _, err := NewOwnedRoutePlanner(nil, p); err == nil {
		t.Fatal("nil task constructor context accepted")
	}
	if _, err := planner.Plan(nil, "army:stack", "t3"); err == nil {
		t.Fatal("nil task query context accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := planner.Plan(ctx, "army:stack", "t3"); !errors.Is(err, context.Canceled) {
		t.Fatal("task cancellation ignored")
	}
}
