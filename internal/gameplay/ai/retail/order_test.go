package retail

import (
	"context"
	"testing"
)

func orderFact(value bool) GoalDecision { return GoalDecision{Value: value, Known: true} }
func TestNativeTargetValidForOrderKeepsExactMaskSwitchAndMissingFacts(t *testing.T) {
	// ArmyData::TargetValidForOrder: initial city/army OR then an EXACT
	// TargetPretest switch, not an invented OR over every compound flag.
	empty := OrderTargetObservation{City: orderFact(false), Army: orderFact(false), FirstSpecialForces: orderFact(false), FirstCanSettle: orderFact(false), FirstCanBeSued: orderFact(false), TradeRoute: orderFact(false), Improvement: orderFact(false)}
	for _, test := range []struct {
		mask         OrderTargetMask
		facts        OrderTargetObservation
		value, known bool
	}{{OrderTargetNone, OrderTargetObservation{}, true, true}, {0, OrderTargetObservation{}, false, true}, {OrderTargetMove, OrderTargetObservation{}, true, true}, {OrderTargetAdjacent, OrderTargetObservation{}, true, true}, {OrderTargetCityEnemy | OrderTargetCityOwn, OrderTargetObservation{City: orderFact(true)}, true, true}, {OrderTargetCityEnemy | OrderTargetArmyEnemy, OrderTargetObservation{City: orderFact(false), Army: orderFact(true)}, true, true}, {OrderTargetCityEnemy | OrderTargetNone, empty, false, true}, {OrderTargetAttack, OrderTargetObservation{Army: orderFact(true)}, true, true}, {OrderTargetSpecialEnemy, OrderTargetObservation{Army: orderFact(true), FirstSpecialForces: orderFact(true)}, true, true}, {OrderTargetSpecialEnemy, OrderTargetObservation{Army: orderFact(false)}, false, true}, {OrderTargetSettlerEnemy, OrderTargetObservation{Army: orderFact(true), FirstCanSettle: orderFact(true)}, true, true}, {OrderTargetTradeEnemy, OrderTargetObservation{Army: orderFact(true), FirstCanBeSued: orderFact(true)}, true, true}, {OrderTargetTradeRoute, OrderTargetObservation{TradeRoute: orderFact(true)}, true, true}, {OrderTargetImprovement, OrderTargetObservation{Improvement: orderFact(true)}, true, true}, {OrderTargetTransport, OrderTargetObservation{}, false, true}, {OrderTargetCityOwn, OrderTargetObservation{}, false, false}} {
		result, err := AssessOrderTarget(context.Background(), test.mask, test.facts)
		if err != nil || result.Value != test.value || result.Known != test.known {
			t.Fatalf("native target mask %x -> %+v %v want %t/%t", test.mask, result, err, test.value, test.known)
		}
	}
}
func nativeOrderFacts() ArmyOrderFacts {
	return ArmyOrderFacts{TargetValid: orderFact(true), CurrentTargetValid: orderFact(false), CanEnter: orderFact(true), CargoCanEnter: orderFact(true), SamePosition: orderFact(false), Adjacent: orderFact(true), AttackEligible: orderFact(true), SpecialOwnTile: orderFact(true), CanAfford: orderFact(true), Actors: []OrderActorFacts{{UnitID: "actor", Valid: orderFact(true), Ready: orderFact(true)}}}
}
func TestNativeArmyTestOrderHereRetainsAllSixResultsAndFirstGatePrecedence(t *testing.T) {
	for _, test := range []struct {
		name       string
		rangeValue int64
		change     func(*ArmyOrderFacts)
		want       GoalOrderTest
	}{{"ok", 1, func(*ArmyOrderFacts) {}, GoalOrderOK}, {"illegal despite missing target", 1, func(f *ArmyOrderFacts) { f.Actors[0].Valid = orderFact(false); f.TargetValid = GoalDecision{} }, GoalOrderIllegal}, {"ranged needs target before gold", 1, func(f *ArmyOrderFacts) { f.TargetValid = orderFact(false); f.CanAfford = orderFact(false) }, GoalOrderNeedsTarget}, {"local invalid before gold", 0, func(f *ArmyOrderFacts) { f.TargetValid = orderFact(false); f.CanAfford = orderFact(false) }, GoalOrderInvalidTarget}, {"gold before readiness", 1, func(f *ArmyOrderFacts) { f.CanAfford = orderFact(false); f.Actors[0].Ready = orderFact(false) }, GoalOrderLacksGold}, {"no movement", 1, func(f *ArmyOrderFacts) { f.Actors[0].Ready = orderFact(false) }, GoalOrderNoMovement}, {"later ready actor overrides earlier spent", 1, func(f *ArmyOrderFacts) {
		f.Actors[0].Ready = orderFact(false)
		f.Actors = append(f.Actors, OrderActorFacts{UnitID: "later", Valid: orderFact(true), Ready: orderFact(true)})
	}, GoalOrderOK}, {"unknown earlier actor irrelevant to later ready", 1, func(f *ArmyOrderFacts) { f.Actors = append([]OrderActorFacts{{UnitID: "unknown"}}, f.Actors...) }, GoalOrderOK}, {"current valid bypasses blocked target entry", 0, func(f *ArmyOrderFacts) { f.CanEnter = orderFact(false); f.CurrentTargetValid = orderFact(true) }, GoalOrderOK}} {
		t.Run(test.name, func(t *testing.T) {
			f := nativeOrderFacts()
			test.change(&f)
			result, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: test.rangeValue}, OrderArmy, f)
			if err != nil || !result.Known || result.Value != test.want {
				t.Fatalf("source TestOrderHere %+v/%v want %v", result, err, test.want)
			}
		})
	}
}
func TestNativeArmyAndCargoHereHaveDifferentGateChronology(t *testing.T) {
	f := nativeOrderFacts()
	f.SamePosition = orderFact(true)
	f.TargetValid = orderFact(false)
	f.CurrentTargetValid = orderFact(true)
	normal, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: 1}, OrderArmy, f)
	if err != nil || normal.Value != GoalOrderNeedsTarget || !normal.Known {
		t.Fatalf("ranged native current validity must be disabled %+v/%v", normal, err)
	}
	cargo, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: 1}, OrderCargo, f)
	if err != nil || !cargo.Known || cargo.Value != GoalOrderNeedsTarget {
		t.Fatalf("cargo same-position target prompt %+v/%v", cargo, err)
	}
	f.SamePosition = orderFact(false)
	f.TargetValid = orderFact(true)
	f.Adjacent = orderFact(false)
	policy := ArmyOrderPolicy{Range: 1, Targets: OrderTargetAdjacent}
	normal, _ = AssessArmyOrderHere(context.Background(), policy, OrderArmy, f)
	cargo, _ = AssessArmyOrderHere(context.Background(), policy, OrderCargo, f)
	if !normal.Known || normal.Value != GoalOrderInvalidTarget || !cargo.Known || cargo.Value != GoalOrderOK {
		t.Fatalf("cargo cannot inherit army-only adjacency gate normal=%+v cargo=%+v", normal, cargo)
	}
	f.CargoCanEnter = orderFact(false)
	f.CurrentTargetValid = orderFact(true)
	cargo, _ = AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{}, OrderCargo, f)
	if !cargo.Known || cargo.Value != GoalOrderInvalidTarget {
		t.Fatal("cargo borrowed current army target validity")
	}
}
func TestNativeArmyHerePreservesTransportOverrideAndTargetOnlyOwnerGates(t *testing.T) {
	f := nativeOrderFacts()
	f.AttackEligible = orderFact(false)
	f.SpecialOwnTile = orderFact(false)
	f.CanEnter = orderFact(false)
	f.LoadCurrent = orderFact(false)
	f.LoadTarget = orderFact(true)
	policy := ArmyOrderPolicy{Targets: OrderTargetTransport | OrderTargetAttack | OrderTargetSpecialEnemy}
	result, err := AssessArmyOrderHere(context.Background(), policy, OrderArmy, f)
	if err != nil || !result.Known || result.Value != GoalOrderOK {
		t.Fatalf("transport must override earlier native target gates %+v/%v", result, err)
	}
	policy.Targets = OrderTargetAttack
	result, _ = AssessArmyOrderHere(context.Background(), policy, OrderArmy, f)
	if !result.Known || result.Value != GoalOrderInvalidTarget {
		t.Fatal("ordinary attack-target foreign-presence restriction omitted")
	}
	policy = ArmyOrderPolicy{Range: 1, Teleport: true}
	f.SamePosition = orderFact(true)
	result, _ = AssessArmyOrderHere(context.Background(), policy, OrderArmy, f)
	if !result.Known || result.Value != GoalOrderNeedsTarget {
		t.Fatal("self teleport native target suppression omitted")
	}
}
func TestNativeOrderHereDoesNotInventUnknownTargetGoldCapabilityOrReadiness(t *testing.T) {
	for _, change := range []func(*ArmyOrderFacts){func(f *ArmyOrderFacts) { f.TargetValid = GoalDecision{} }, func(f *ArmyOrderFacts) { f.CanAfford = GoalDecision{} }, func(f *ArmyOrderFacts) { f.Actors[0].Valid = GoalDecision{} }, func(f *ArmyOrderFacts) { f.Actors[0].Ready = GoalDecision{} }} {
		f := nativeOrderFacts()
		change(&f)
		result, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Range: 1}, OrderArmy, f)
		if err != nil || result.Known {
			t.Fatalf("unavailable source facts silently became a native result %+v/%v", result, err)
		}
	}
	// Unknown target validity does not matter if either branch proves the SAME
	// invalid result via the later known nonadjacent gate.
	f := nativeOrderFacts()
	f.TargetValid = GoalDecision{}
	f.Adjacent = orderFact(false)
	result, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{Targets: OrderTargetAdjacent}, OrderArmy, f)
	if err != nil || !result.Known || result.Value != GoalOrderInvalidTarget {
		t.Fatalf("independently agreeing target branches lost %+v/%v", result, err)
	}
}
