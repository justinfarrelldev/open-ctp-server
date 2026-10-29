package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"reflect"
	"testing"
)

func TestOwnedReadinessRejectsIncompleteOrUnsupportedPolicyAndOwnedFacts(t *testing.T) {
	p := ownCapabilityFixture()
	p.Rules.UnitActions = &visibility.UnitActionPolicyProjection{Version: rules.OriginalUnitActionStateVersion, SpecialActionMoveCost: 100}
	if _, err := ObserveOwnedSpecialReadiness(context.Background(), p); err == nil {
		t.Fatal("native policy without movement profile accepted")
	}
	p.Rules.Movement = &rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1}
	p.Units[0].ActionState = &engine.UnitActionState{Version: "post-retail"}
	if _, err := ObserveOwnedSpecialReadiness(context.Background(), p); err == nil {
		t.Fatal("unsupported own flags trusted")
	}
	p.Units[0].ActionState = nil
	p.Rules.UnitActions.SpecialActionMoveCost = 0
	if _, err := ObserveOwnedSpecialReadiness(context.Background(), p); err == nil {
		t.Fatal("absent special cost treated as free")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveOwnedSpecialReadiness(ctx, p); err == nil {
		t.Fatal("cancelled owned readiness returned data")
	}
}
func TestOwnedReadinessIgnoresForeignActionStateAndOwnsOutput(t *testing.T) {
	p := ownCapabilityFixture()
	p.Rules.Movement = &rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1}
	p.Rules.UnitActions = &visibility.UnitActionPolicyProjection{Version: rules.OriginalUnitActionStateVersion, SpecialActionMoveCost: 100}
	first := true
	p.Units[0].FirstMove = &first
	p.Units = append(p.Units, visibility.UnitProjection{ID: "foreign", OwnerID: "enemy", ActionState: &engine.UnitActionState{Version: "foreign-private-garbage"}})
	before, err := ObserveOwnedSpecialReadiness(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	p.Units[2].ActionState = nil
	p.Units[2].Movement = 123456
	after, err := ObserveOwnedSpecialReadiness(context.Background(), p)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("foreign action state influenced own observation")
	}
	before.Units[0].Ready.Value = false
	again, err := ObserveOwnedSpecialReadiness(context.Background(), p)
	if err != nil || !reflect.DeepEqual(after, again) {
		t.Fatal("caller changed future readiness observations")
	}
}
