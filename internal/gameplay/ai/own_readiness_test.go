package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func TestOwnedSpecialReadinessUsesActingCargoNotCarrier(t *testing.T) {
	p := ownCapabilityFixture()
	p.Rules.UnitActions = &visibility.UnitActionPolicyProjection{Version: rules.OriginalUnitActionStateVersion, SpecialActionMoveCost: 100}
	p.Rules.Movement = &rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1}
	p.Rules.Units[0].TransportCapacity = 3
	p.Units[1].ArmyID = ""
	p.Units[1].TransportID = "a"
	p.Units[1].TileID = ""
	notFirst := false
	for i := range p.Units {
		p.Units[i].Movement = 200
		p.Units[i].FirstMove = &notFirst
		p.Units[i].ActionState = engine.NewUnitActionState(&rules.RuntimeRules{UnitActionStateVersion: rules.OriginalUnitActionStateVersion})
	}
	*p.Units[0].ActionState.UsedSpecial = true
	observation, err := ObserveOwnedSpecialReadiness(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(observation.Units) != 2 || observation.Units[0].UnitID != "a" || observation.Units[0].Ready.Value || !observation.Units[0].Ready.Known || observation.Units[1].UnitID != "b" || !observation.Units[1].Ready.Value || !observation.Units[1].Ready.Known || !observation.Units[1].Cargo || observation.Units[1].AgentID != "army:stack" {
		t.Fatalf("cargo borrowed readiness or lost own parent binding %+v", observation)
	}
	*p.Units[0].ActionState.UsedSpecial = false
	*p.Units[1].ActionState.Fought = true
	opposite, err := ObserveOwnedSpecialReadiness(context.Background(), p)
	if err != nil || !opposite.Units[0].Ready.Value || opposite.Units[1].Ready.Value || !opposite.Units[1].Ready.Known {
		t.Fatalf("spent cargo borrowed ready carrier %+v/%v", opposite, err)
	}
	p.Units[1].ActionState = nil
	unknown, err := ObserveOwnedSpecialReadiness(context.Background(), p)
	if err != nil || unknown.Units[1].Ready.Known {
		t.Fatal("unrecorded acting cargo history defaulted to ready/spent")
	}
	first := true
	p.Units[1].FirstMove = &first
	p.Units[1].Movement = 0
	fresh, err := ObserveOwnedSpecialReadiness(context.Background(), p)
	if err != nil || !fresh.Units[1].Ready.Known || !fresh.Units[1].Ready.Value {
		t.Fatal("native FIRST MOVE branch lost to missing history/zero MP")
	}
	p.Rules.UnitActions = nil
	legacy, err := ObserveOwnedSpecialReadiness(context.Background(), p)
	if err != nil || legacy.Units[0].Ready.Known || legacy.Units[1].Ready.Known {
		t.Fatal("missing pinned native observation semantics silently certified")
	}
}
