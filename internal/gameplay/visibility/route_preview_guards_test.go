package visibility

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

type routePreviewCancelContext struct {
	context.Context
	calls  int
	cancel context.CancelFunc
}

func (c *routePreviewCancelContext) Err() error {
	c.calls++
	if c.calls == 2 {
		c.cancel()
	}
	return c.Context.Err()
}

type routePreviewMutationContext struct {
	context.Context
	calls  int
	mutate func()
}

func (c *routePreviewMutationContext) Err() error {
	c.calls++
	if c.calls == 3 {
		c.mutate()
	}
	return c.Context.Err()
}
func TestRoutePreviewOwnsNavigationBeforeBorrowedContextCallbacks(t *testing.T) {
	p := routePreviewProjection()
	p.Units[0].Movement = 50 // first-move exception is needed for the first100-cost leg
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	ctx := &routePreviewMutationContext{Context: context.Background(), mutate: func() {
		p.Rules.ContentHash = "changed"
		p.Rules.Movement.RetailMovementVersion = 0
		*p.Units[0].FirstMove = false
		p.Units[0].Movement = 0
		p.Tiles[0].Planning.Domains[0] = "unknown"
	}}
	result, err := PreviewMovementRoute(ctx, p, q)
	if err != nil || result == nil || result.Status != "complete" || result.ContentHash != q.ContentHash || len(result.Legs) != 4 {
		t.Fatal("borrowed callback changed snapshotted route", result, err)
	}
	for n, leg := range result.Legs {
		if leg.OwnerTurnOffset != n {
			t.Fatal("borrowed first-move state changed budget", leg)
		}
	}
	if ctx.calls < 3 {
		t.Fatal("mutating callback was not reached")
	}
}

func TestRoutePreviewEndedOrResolvingFrameCannotInventFutureOwnerBudgets(t *testing.T) {
	for _, status := range []string{"ended", "resolving"} {
		p := routePreviewProjection()
		p.TurnContext = &TurnContext{Revision: p.Revision, Turn: p.Turn, Status: status}
		q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
		result, err := PreviewMovementRoute(context.Background(), p, q)
		if err != nil || result == nil || result.Status != "unavailable" || len(result.Legs) != 0 {
			t.Fatal("closed frame invented future budgets", status, result, err)
		}
	}
}

func TestRoutePreviewCancellationNeverPublishesPartialResult(t *testing.T) {
	p := routePreviewProjection()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	borrowed := &routePreviewCancelContext{Context: ctx, cancel: cancel}
	result, err := PreviewMovementRoute(borrowed, p, RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash})
	if !errors.Is(err, context.Canceled) || result != nil {
		t.Fatal("mid-query cancellation returned a partial/available forecast", result, err, borrowed.calls)
	}
}

func TestRoutePreviewUnknownNativeTransitAndUnprojectedFuelFailClosed(t *testing.T) {
	for _, variant := range []string{"absent-transit", "crash-flag-zero-max", "exact-movement"} {
		t.Run(variant, func(t *testing.T) {
			p := routePreviewProjection()
			switch variant {
			case "absent-transit":
				p.Rules.NativeTransitVersion = rules.NativeTransitVersion
			case "crash-flag-zero-max":
				p.Units[0].Effects = []engine.Effect{{Kind: engine.EffectNoFuelThenCrash}}
			case "exact-movement":
				p.Units[0].NativeMovement = &engine.NativeUnitMovement{Version: rules.NativeUnitMovementVersion, Current: 99.5}
			}
			q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
			result, err := PreviewMovementRoute(context.Background(), p, q)
			if err != nil || result == nil || result.Status != "unavailable" || len(result.Legs) != 0 {
				t.Fatal("unknown selected movement/fuel/transit became a valid route", result, err)
			}
		})
	}
}

func TestRoutePreviewAppliesWholeArmyIgnoreZOC(t *testing.T) {
	for _, group := range []bool{false, true} {
		p := routePreviewProjection()
		p.Units[0].Effects = []engine.Effect{{Kind: engine.EffectIgnoreZOC}}
		if group {
			p.Units[0].ArmyID = "army"
			other := p.Units[0]
			other.ID = "other"
			other.Effects = nil
			p.Units = append(p.Units, other)
		}
		for _, tile := range p.Tiles {
			tile.Planning.EnemyZOC = tile.X == 1
		}
		want := "complete"
		if group {
			want = "blocked"
		}
		q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
		result, err := PreviewMovementRoute(context.Background(), p, q)
		if err != nil || result == nil || result.Status != want {
			t.Fatal("route used the wrong army ZOC policy", group, result, err)
		}
	}
}

func TestRoutePreviewTinyToroidalGeometryDoesNotRepeatCells(t *testing.T) {
	p := routePreviewProjection()
	p.World = &WorldProjection{Width: 2, Height: 1, WrapX: true, WrapY: true}
	p.Units[0].TileID = "0,0"
	p.Tiles = p.Tiles[:2]
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	result, err := PreviewMovementRoute(context.Background(), p, q)
	if err != nil || result == nil || result.Status != "complete" || len(result.Legs) != 1 || result.Legs[0].TileID != "1,0" || result.Legs[0].OwnerTurnOffset != 0 {
		t.Fatal("tiny wrap duplicated, skipped or mispriced a leg", result, err)
	}
	q.TargetX = 2
	if result, err := PreviewMovementRoute(context.Background(), p, q); err == nil || result != nil {
		t.Fatal("request was silently wrapped rather than bound to exact destination", result, err)
	}
}
