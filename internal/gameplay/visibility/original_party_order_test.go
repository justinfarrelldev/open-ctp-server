package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNativePartyAdvertisementUsesPinnedSinglePriceAndActualReadiness(t *testing.T) {
	p := settlementProjection()
	p.Units[0].Effects = []engine.Effect{{Kind: engine.EffectThrowParty}}
	p.Units[0].Movement = 150
	first := false
	p.Units[0].FirstMove = &first
	runtime := rules.RuntimeRules{UnitActionStateVersion: rules.OriginalUnitActionStateVersion}
	p.Units[0].ActionState = engine.NewUnitActionState(&runtime)
	p.Cities = []CityProjection{{ID: "foreign", OwnerID: "b", TileID: "near"}}
	p.Diplomacy = &DiplomacyProjection{Gold: 499}
	distance := 1
	p.Rules = &RulesProjection{OrderSchemaVersion: rules.OriginalOrderSchemaVersion, OrderBindingsVersion: rules.OriginalOrderBindingsVersion, OrderBindings: []rules.RuntimeOrderBinding{{Command: engine.CommandThrowParty, OrderID: "ORDER_THROW_PARTY"}}, Orders: []rules.RuntimeOrderDefinition{{ID: "ORDER_THROW_PARTY", EventName: "ThrowPartyOrder", Gold: 500, Move: 100, Range: &distance, TargetPretest: []string{"EnemyCity"}, UnitPretest: []string{"ThrowParty"}}}, UnitActions: &UnitActionPolicyProjection{Version: rules.OriginalUnitActionStateVersion, SpecialActionMoveCost: 100}}
	count := func() int {
		n := 0
		for _, a := range unitActions(p, "a") {
			if a.Command == engine.CommandThrowParty {
				n++
			}
		}
		return n
	}
	if count() != 0 {
		t.Fatal("native500 party advertised at legacy100 affordability")
	}
	p.Diplomacy.Gold = 500
	p.Units[0].ActionState.Version = "future"
	if count() != 0 {
		t.Fatal("unsupported native action history was trusted by party advertisement")
	}
	p.Units[0].ActionState.Version = rules.OriginalUnitActionStateVersion
	if count() != 1 {
		t.Fatal("funded ready native party not advertised")
	}
	*p.Units[0].ActionState.UsedSpecial = true
	if count() != 0 {
		t.Fatal("spent native party unit advertised")
	}
	first = true
	p.Units[0].Movement = 0
	if count() != 1 {
		t.Fatal("native FIRST_MOVE readiness at zero MP lost to legacy action-list gate")
	}
	p.Rules.OrderBindingsVersion = ""
	p.Rules.OrderBindings = nil
	if count() != 0 {
		t.Fatal("legacy zero-MP permission silently changed")
	}
	p.Units[0].Movement = 150
	p.Diplomacy.Gold = 100
	if count() != 1 {
		t.Fatal("legacy100 party affordability migrated")
	}
}
