package retail

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// OrderTargetMask retains the original order.cdb bits, including the explicit
// None bit (NOT zero). TargetValidForOrder switches on the entire mask.
type OrderTargetMask uint16

const (
	OrderTargetNone OrderTargetMask = 1 << iota
	OrderTargetCityEnemy
	OrderTargetCityOwn
	OrderTargetArmyEnemy
	OrderTargetSpecialEnemy
	OrderTargetSettlerEnemy
	OrderTargetTradeEnemy
	OrderTargetTradeRoute
	OrderTargetImprovement
	OrderTargetMove
	OrderTargetAttack
	OrderTargetTransport
	OrderTargetAdjacent
)
const allOrderTargetMasks = OrderTargetNone | OrderTargetCityEnemy | OrderTargetCityOwn | OrderTargetArmyEnemy | OrderTargetSpecialEnemy | OrderTargetSettlerEnemy | OrderTargetTradeEnemy | OrderTargetTradeRoute | OrderTargetImprovement | OrderTargetMove | OrderTargetAttack | OrderTargetTransport | OrderTargetAdjacent

type OrderTargetObservation struct {
	City, Army                                         GoalDecision
	FirstSpecialForces, FirstCanSettle, FirstCanBeSued GoalDecision
	TradeRoute, Improvement                            GoalDecision
}

// AssessOrderTarget ports ArmyData::TargetValidForOrder's presence/first-unit
// checks, not ownership, treaties, full target legality or ordinary permission.
// All Known facts must be current observer-authorized facts, never estimates of
// hidden cell occupancy or a fabricated first unit from a lossy sorted roster.
func AssessOrderTarget(ctx context.Context, mask OrderTargetMask, facts OrderTargetObservation) (GoalDecision, error) {
	if err := scheduleContext(ctx); err != nil {
		return GoalDecision{}, err
	}
	if mask&^allOrderTargetMasks != 0 {
		return GoalDecision{}, fmt.Errorf("unsupported native order target mask")
	}
	result := GoalDecision{Known: true}
	if mask&(OrderTargetCityEnemy|OrderTargetCityOwn) != 0 {
		result = facts.City
	}
	if mask&OrderTargetArmyEnemy != 0 {
		result = goalOr(result, facts.Army)
	}
	switch mask {
	case OrderTargetNone, OrderTargetMove, OrderTargetAdjacent:
		result = orderFactKnown(true)
	case OrderTargetSpecialEnemy:
		result = goalOr(result, goalAnd(facts.Army, facts.FirstSpecialForces))
	case OrderTargetSettlerEnemy:
		result = goalOr(result, goalAnd(facts.Army, facts.FirstCanSettle))
	case OrderTargetTradeEnemy:
		result = goalOr(result, goalAnd(facts.Army, facts.FirstCanBeSued))
	case OrderTargetTradeRoute:
		result = goalOr(result, facts.TradeRoute)
	case OrderTargetImprovement:
		result = goalOr(result, facts.Improvement)
	case OrderTargetAttack:
		result = goalOr(result, goalOr(facts.City, facts.Army))
	}
	if err := ctx.Err(); err != nil {
		return GoalDecision{}, err
	}
	return result, nil
}

type ArmyOrderMode uint8

const (
	OrderArmy ArmyOrderMode = iota
	OrderCargo
)
const MaxOrderTestActors = 65536

type ArmyOrderPolicy struct {
	Range    int64
	Targets  OrderTargetMask
	Teleport bool
}
type OrderActorFacts struct {
	UnitID       string
	Valid, Ready GoalDecision
}

// Actors is the COMPLETE admitted own top-level or direct cargo actor list.
// Missing individual capabilities/readiness stay unknown; an actual empty cargo
// list is illegal, whereas unavailable graph knowledge must not be passed as [].
type ArmyOrderFacts struct {
	TargetValid, CurrentTargetValid                  GoalDecision
	SamePosition, Adjacent                           GoalDecision
	AttackEligible, SpecialOwnTile                   GoalDecision
	CanEnter, CargoCanEnter, LoadTarget, LoadCurrent GoalDecision
	CanAfford                                        GoalDecision
	Actors                                           []OrderActorFacts
}
type ArmyOrderDecision struct {
	Value GoalOrderTest
	Known bool
	// Source Pretest_Bid may need only a rejection predicate, not the exact enum.
	BidPass GoalDecision
}

// A vector retains independently agreeing enum branches without exponentially
// enumerating unknown observations. Unknown output is conservatively tagged
// Illegal with Known=false, never a fabricated successful native order result.
type orderResultVector [GoalOrderNoMovement + 1]GoalDecision

func orderFactKnown(value bool) GoalDecision { return GoalDecision{Value: value, Known: true} }
func orderResult(value GoalOrderTest) orderResultVector {
	var result orderResultVector
	for i := range result {
		result[i] = orderFactKnown(GoalOrderTest(i) == value)
	}
	return result
}
func chooseOrderResult(condition GoalDecision, yes, no orderResultVector) orderResultVector {
	var result orderResultVector
	for i := range result {
		result[i] = goalChoice(condition, yes[i], no[i])
	}
	return result
}
func nativeOrderDecision(result orderResultVector, mode ArmyOrderMode) ArmyOrderDecision {
	decision := ArmyOrderDecision{Value: GoalOrderIllegal}
	for i, value := range result {
		if value.Known && value.Value {
			decision.Value = GoalOrderTest(i)
			decision.Known = true
			break
		}
	}
	// Project the possible enum domain onto the source rejection predicate.
	// Unknown ILLEGAL vs INVALID_TARGET still proves cargo rejection; OR-ing
	// their separate unknown booleans would incorrectly discard that certainty.
	canAccept, canReject := false, false
	for index, value := range result {
		if value.Known && !value.Value {
			continue
		}
		outcome := GoalOrderTest(index)
		if outcome == GoalOrderIllegal || mode == OrderCargo && outcome == GoalOrderInvalidTarget {
			canReject = true
		} else {
			canAccept = true
		}
	}
	if canAccept && !canReject {
		decision.BidPass = GoalDecision{Value: true, Known: true}
	} else if canReject && !canAccept {
		decision.BidPass = GoalDecision{Known: true}
	}
	return decision
}

// AssessArmyOrderHere ports the DIFFERENT source TestOrderHere and
// CargoTestOrderHere branch chronology. Cargo Ready must belong to the acting
// cargo unit (AI-036), and nullable cargo iteration is excluded by AI-018.
// An OK capability result is still not an ordinary command/target permission.
func AssessArmyOrderHere(ctx context.Context, policy ArmyOrderPolicy, mode ArmyOrderMode, facts ArmyOrderFacts) (ArmyOrderDecision, error) {
	unavailable := ArmyOrderDecision{Value: GoalOrderIllegal}
	if err := scheduleContext(ctx); err != nil {
		return unavailable, err
	}
	if policy.Range < 0 || policy.Range > math.MaxInt32 || policy.Targets&^allOrderTargetMasks != 0 || mode > OrderCargo || len(facts.Actors) > MaxOrderTestActors {
		return unavailable, fmt.Errorf("invalid/unbounded native order test")
	}
	anyValid, anyReady := orderFactKnown(false), orderFactKnown(false)
	seen := make(map[string]bool, len(facts.Actors))
	for _, actor := range facts.Actors {
		if err := ctx.Err(); err != nil {
			return unavailable, err
		}
		if strings.TrimSpace(actor.UnitID) == "" || !utf8.ValidString(actor.UnitID) || len(actor.UnitID) > 4096 || seen[actor.UnitID] {
			return unavailable, fmt.Errorf("invalid/duplicate native order actor")
		}
		seen[actor.UnitID] = true
		anyValid = goalOr(anyValid, actor.Valid)
		anyReady = goalOr(anyReady, goalAnd(actor.Valid, actor.Ready))
	}
	// Readiness is consulted only AFTER shared target and gold gates, but an
	// actual later ready actor overrides earlier valid/spent or unknown actors.
	result := chooseOrderResult(anyReady, orderResult(GoalOrderOK), orderResult(GoalOrderNoMovement))
	result = chooseOrderResult(facts.CanAfford, result, orderResult(GoalOrderLacksGold))
	target, current := facts.TargetValid, orderFactKnown(false)
	if mode == OrderCargo {
		if policy.Range == 0 {
			target = goalAnd(target, facts.CargoCanEnter)
		}
		result = chooseOrderResult(target, result, orderResult(GoalOrderInvalidTarget))
		if policy.Range > 0 {
			result = chooseOrderResult(facts.SamePosition, orderResult(GoalOrderNeedsTarget), result)
		}
	} else {
		if policy.Range == 0 {
			current = facts.CurrentTargetValid
		}
		if policy.Teleport {
			target = goalChoice(facts.SamePosition, orderFactKnown(false), target)
		}
		if policy.Targets&OrderTargetAttack != 0 {
			target = goalAnd(target, facts.AttackEligible)
			current = goalAnd(current, facts.AttackEligible)
		}
		if policy.Targets&OrderTargetSpecialEnemy != 0 {
			target = goalAnd(target, facts.SpecialOwnTile)
			current = goalAnd(current, facts.SpecialOwnTile)
		}
		// Native transport replaces BOTH earlier target predicates. Do not AND it
		// into those predicates or inherit this army-only override in cargo tests.
		if policy.Targets&OrderTargetTransport != 0 {
			target, current = facts.LoadTarget, facts.LoadCurrent
		} else if policy.Range == 0 {
			target = goalAnd(target, facts.CanEnter)
		}
		if policy.Targets&OrderTargetAdjacent != 0 {
			result = chooseOrderResult(goalOr(facts.SamePosition, facts.Adjacent), result, orderResult(GoalOrderInvalidTarget))
		}
		invalid := GoalOrderInvalidTarget
		if policy.Range > 0 {
			invalid = GoalOrderNeedsTarget
		}
		result = chooseOrderResult(goalOr(target, current), result, orderResult(invalid))
	}
	result = chooseOrderResult(anyValid, result, orderResult(GoalOrderIllegal))
	if err := ctx.Err(); err != nil {
		return unavailable, err
	}
	return nativeOrderDecision(result, mode), nil
}
