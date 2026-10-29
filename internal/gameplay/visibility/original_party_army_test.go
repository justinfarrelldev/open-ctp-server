package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNativePartyAdvertisementRequiresAllCurrentOwnArmyMembersReady(t *testing.T) {
	first := false
	runtime := rules.RuntimeRules{UnitActionStateVersion: rules.OriginalUnitActionStateVersion}
	distance := 1
	p := Projection{ViewerPlayerID: "a", Rules: &RulesProjection{OrderBindingsVersion: rules.OriginalOrderBindingsVersion, OrderBindings: []rules.RuntimeOrderBinding{{Command: engine.CommandThrowParty, OrderID: "ORDER_THROW_PARTY"}}, Orders: []rules.RuntimeOrderDefinition{{ID: "ORDER_THROW_PARTY", EventName: "ThrowPartyOrder", Gold: 500, Move: 100, Range: &distance, UnitPretest: []string{"ThrowParty"}, TargetPretest: []string{"EnemyCity"}}}, UnitActions: &UnitActionPolicyProjection{Version: rules.OriginalUnitActionStateVersion, SpecialActionMoveCost: 100}}, Units: []UnitProjection{{ID: "actor", OwnerID: "a", ArmyID: "group", Movement: 300, FirstMove: &first, ActionState: engine.NewUnitActionState(&runtime)}, {ID: "escort", OwnerID: "a", ArmyID: "group", Movement: 300, FirstMove: &first, ActionState: engine.NewUnitActionState(&runtime)}}}
	*p.Units[1].ActionState.UsedSpecial = true
	if projectedPartyUnitAllowed(p, p.Units[0]) {
		t.Fatal("native acting-unit UI bypassed unready escort's ALL-member execution guard")
	}
	*p.Units[1].ActionState.UsedSpecial = false
	if !projectedPartyUnitAllowed(p, p.Units[0]) {
		t.Fatal("all-ready native party army not available")
	}
	p.Units = append(p.Units, UnitProjection{ID: "private", OwnerID: "enemy", ArmyID: "group", Movement: -999})
	if !projectedPartyUnitAllowed(p, p.Units[0]) {
		t.Fatal("foreign private movement influenced own army readiness")
	}
}
