package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNativeEmbassyAdvertisementsUseIndependentFeePeaceAndAllMemberReadiness(t *testing.T) {
	p := settlementProjection()
	p.Units[0].Effects = []engine.Effect{{Kind: engine.EffectSpecialEmbassy}}
	p.Units[0].Movement = 150
	first := false
	p.Units[0].FirstMove = &first
	p.Units[0].ActionState = engine.NewUnitActionState(&rules.RuntimeRules{UnitActionStateVersion: rules.OriginalUnitActionStateVersion})
	p.Cities = []CityProjection{{ID: "foreign", OwnerID: "b", TileID: "near"}}
	p.Diplomacy = &DiplomacyProjection{Gold: 39}
	distance := 1
	p.Rules = &RulesProjection{OrderBindingsVersion: rules.OriginalOrderBindingsVersion, OrderBindings: []rules.RuntimeOrderBinding{{Command: engine.CommandEstablishEmbassy, OrderID: "ORDER_ESTABLISH_EMBASSY"}}, Orders: []rules.RuntimeOrderDefinition{{ID: "ORDER_ESTABLISH_EMBASSY", EventName: "EstablishEmbassyOrder", Gold: 40, Move: 200, Range: &distance, UnitPretest: []string{"EstablishEmbassy"}, TargetPretest: []string{"EnemyCity"}}}, UnitActions: &UnitActionPolicyProjection{Version: rules.OriginalUnitActionStateVersion, SpecialActionMoveCost: 100}}
	count := func() int {
		n := 0
		for _, a := range unitActions(p, "a") {
			if a.Command == engine.CommandEstablishEmbassy {
				n++
			}
		}
		return n
	}
	if count() != 0 {
		t.Fatal("unfunded native embassy advertised using free legacy costs")
	}
	p.Diplomacy.Gold = 40
	if count() != 1 {
		t.Fatal("funded ready embassy missing")
	}
	*p.Units[0].ActionState.UsedSpecial = true
	if count() != 0 {
		t.Fatal("spent embassy actor advertised")
	}
	first = true
	p.Units[0].Movement = 0
	if count() != 1 {
		t.Fatal("source first-move embassy allowance lost")
	}
	p.Diplomacy.Relations = []DiplomacyRelationProjection{{TargetPlayerID: "b", Regard: "hotwar"}}
	if count() != 0 {
		t.Fatal("war-target native embassy advertised")
	}
	p.Rules.OrderBindingsVersion = ""
	p.Rules.OrderBindings = nil
	p.Units[0].Movement = 150
	p.Diplomacy.Gold = 0
	if count() != 1 {
		t.Fatal("legacy embassy advertisement silently migrated")
	}
}
