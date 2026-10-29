package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestObservedWeaponsCountsPublicTypesIncludingOwnCargoAndSpace(t *testing.T) {
	// Source ArmyData::CountNuclearUnits counts carrier and cargo public types;
	// not hidden live effects, and no global foreign unit census (AI-001).
	p := visibility.Projection{ViewerPlayerID: "own", Players: []visibility.PlayerIdentity{{ID: "own"}, {ID: "enemy"}, {ID: "unseen"}}, Rules: &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{{ID: "nuclear", Effects: []rules.RuntimeStarterEffect{{Kind: engine.EffectNuclearAttack}}}, {ID: "plain"}}}, Units: []visibility.UnitProjection{{ID: "carrier", OwnerID: "own", TypeID: "nuclear"}, {ID: "cargo", OwnerID: "own", TypeID: "nuclear", TransportID: "carrier"}, {ID: "space", OwnerID: "own", TypeID: "nuclear", InSpace: true}, {ID: "foreign", OwnerID: "enemy", TypeID: "plain", Effects: []engine.Effect{{Kind: engine.EffectNuclearAttack}}}}}
	stocks, err := ObserveWeapons(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(stocks) != 3 || stocks[0].NuclearCount == nil || *stocks[0].NuclearCount != 3 || !stocks[0].Complete || stocks[1].NuclearCount == nil || *stocks[1].NuclearCount != 0 || stocks[1].Complete || stocks[2].NuclearCount == nil || *stocks[2].NuclearCount != 0 || stocks[2].Complete {
		t.Fatalf("observable stockpiles=%+v", stocks)
	}
	p.Units[3].TypeID = "nuclear"
	stocks, err = ObserveWeapons(context.Background(), p)
	if err != nil || *stocks[1].NuclearCount != 1 || stocks[1].Complete {
		t.Fatal("observed foreign nuclear unit not labelled incomplete")
	}
}
func TestObservedWeaponsMissingTypesAndMalformedRosters(t *testing.T) {
	p := visibility.Projection{ViewerPlayerID: "own", Players: []visibility.PlayerIdentity{{ID: "own"}}, Rules: &visibility.RulesProjection{}, Units: []visibility.UnitProjection{{ID: "unknown-type", TypeID: "absent", OwnerID: "own"}}}
	stocks, err := ObserveWeapons(context.Background(), p)
	if err != nil || stocks[0].NuclearCount != nil || stocks[0].Complete {
		t.Fatal("unknown own type became known zero arsenal")
	}
	p.Units = append(p.Units, p.Units[0])
	if _, err := ObserveWeapons(context.Background(), p); err == nil {
		t.Fatal("duplicate observer unit double-counted")
	}
	p.Units = nil
	p.Players = append(p.Players, p.Players[0])
	if _, err := ObserveWeapons(context.Background(), p); err == nil {
		t.Fatal("duplicate public actor admitted")
	}
}
