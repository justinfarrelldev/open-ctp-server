package retail

import (
	"context"
	"testing"
)

// Direct source-ordered all-known control-flow oracle, deliberately unlike the
// production enum-vector evaluator. AI-036 uses the acting cargo actor's Ready;
// nil cargo lists are represented by a complete empty slice (AI-018). This is a
// source-based Go regression oracle, NOT independent original-binary evidence.
func sourceOrderHere(policy ArmyOrderPolicy, mode ArmyOrderMode, f ArmyOrderFacts) GoalOrderTest {
	target, current := f.TargetValid.Value, false
	if mode == OrderArmy {
		current = policy.Range == 0 && f.CurrentTargetValid.Value
		if policy.Teleport && f.SamePosition.Value {
			target = false
		}
		if policy.Targets&OrderTargetAttack != 0 && (target || current) && !f.AttackEligible.Value {
			target = false
			current = false
		}
		if policy.Targets&OrderTargetSpecialEnemy != 0 && !f.SpecialOwnTile.Value {
			target = false
			current = false
		}
		if policy.Targets&OrderTargetTransport != 0 {
			target = f.LoadTarget.Value
			current = f.LoadCurrent.Value
		} else if policy.Range == 0 {
			target = target && f.CanEnter.Value
		}
	} else if policy.Range == 0 {
		target = target && f.CargoCanEnter.Value
	}
	best := GoalOrderIllegal
	for _, actor := range f.Actors {
		if !actor.Valid.Value {
			continue
		}
		if mode == OrderCargo {
			if policy.Range > 0 && f.SamePosition.Value {
				return GoalOrderNeedsTarget
			}
			if !target {
				return GoalOrderInvalidTarget
			}
		} else {
			if policy.Range > 0 && !target && !current {
				return GoalOrderNeedsTarget
			}
			if !target && !current {
				return GoalOrderInvalidTarget
			}
			if policy.Targets&OrderTargetAdjacent != 0 && !f.SamePosition.Value && !f.Adjacent.Value {
				return GoalOrderInvalidTarget
			}
		}
		if !f.CanAfford.Value {
			return GoalOrderLacksGold
		}
		if actor.Ready.Value {
			return GoalOrderOK
		}
		best = GoalOrderNoMovement
	}
	return best
}
func TestNativeOrderVectorMatchesSourceChronologyAcrossKnownGateCombinations(t *testing.T) {
	masks := []OrderTargetMask{0, OrderTargetNone, OrderTargetAdjacent, OrderTargetAttack, OrderTargetSpecialEnemy, OrderTargetTransport, OrderTargetTransport | OrderTargetAttack | OrderTargetSpecialEnemy, OrderTargetAttack | OrderTargetAdjacent}
	actors := [][]OrderActorFacts{nil, {{UnitID: "ready", Valid: orderFact(true), Ready: orderFact(true)}}, {{UnitID: "spent", Valid: orderFact(true), Ready: orderFact(false)}}, {{UnitID: "irrelevant", Valid: orderFact(false), Ready: orderFact(true)}, {UnitID: "later", Valid: orderFact(true), Ready: orderFact(false)}}}
	for bits := 0; bits < 512; bits++ {
		fact := func(bit int) GoalDecision { return orderFact(bits&(1<<bit) != 0) }
		f := ArmyOrderFacts{TargetValid: fact(0), CurrentTargetValid: fact(1), SamePosition: fact(2), Adjacent: fact(3), AttackEligible: fact(4), SpecialOwnTile: fact(5), CanEnter: fact(5), CargoCanEnter: orderFact(!fact(5).Value), LoadTarget: fact(6), LoadCurrent: fact(7), CanAfford: fact(8)}
		for _, mask := range masks {
			for distance := int64(0); distance <= 1; distance++ {
				policy := ArmyOrderPolicy{Range: distance, Targets: mask, Teleport: bits&1 == 0}
				for _, mode := range []ArmyOrderMode{OrderArmy, OrderCargo} {
					for _, list := range actors {
						f.Actors = list
						want := sourceOrderHere(policy, mode, f)
						result, err := AssessArmyOrderHere(context.Background(), policy, mode, f)
						wantBid := want != GoalOrderIllegal && (mode != OrderCargo || want != GoalOrderInvalidTarget)
						if err != nil || !result.Known || result.Value != want || !result.BidPass.Known || result.BidPass.Value != wantBid {
							t.Fatalf("native gate bits=%x mask=%x range=%d mode=%d -> %+v/%v want %d", bits, mask, distance, mode, result, err, want)
						}
					}
				}
			}
		}
	}
}
func TestNativeOrderTestingRejectsMalformedOrCancelledInputs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AssessArmyOrderHere(ctx, ArmyOrderPolicy{}, OrderArmy, ArmyOrderFacts{}); err == nil {
		t.Fatal("cancelled empty army returned illegal")
	}
	if _, err := AssessOrderTarget(ctx, OrderTargetNone, OrderTargetObservation{}); err == nil {
		t.Fatal("cancelled constant target returned true")
	}
	for _, policy := range []ArmyOrderPolicy{{Range: -1}, {Range: 1 << 32}, {Targets: 1 << 15}} {
		if _, err := AssessArmyOrderHere(context.Background(), policy, OrderArmy, nativeOrderFacts()); err == nil {
			t.Fatal("invalid static native order test admitted")
		}
	}
	if _, err := AssessOrderTarget(context.Background(), 1<<15, OrderTargetObservation{}); err == nil {
		t.Fatal("unknown target bit admitted")
	}
	f := nativeOrderFacts()
	f.Actors = append(f.Actors, f.Actors[0])
	if _, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{}, OrderArmy, f); err == nil {
		t.Fatal("duplicate acting unit admitted")
	}
	f.Actors = make([]OrderActorFacts, MaxOrderTestActors+1)
	if _, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{}, OrderArmy, f); err == nil {
		t.Fatal("unbounded order actors admitted")
	}
	if _, err := AssessArmyOrderHere(context.Background(), ArmyOrderPolicy{}, 99, ArmyOrderFacts{}); err == nil {
		t.Fatal("unknown army/cargo mode admitted")
	}
}
