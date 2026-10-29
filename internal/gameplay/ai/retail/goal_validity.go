package retail

import (
	"context"
	"fmt"
	"math"
)

type GoalTargetType uint32

const (
	GoalTargetAttackUnit GoalTargetType = 1 << iota
	GoalTargetSpecialUnit
	GoalTargetCity
	GoalTargetTradeRoute
	GoalTargetImprovement
	GoalTargetEndgame
	GoalTargetUnexplored
	GoalTargetSettleLand
	GoalTargetSettleSea
	GoalTargetGoodyHut
	GoalTargetChokePoint
	GoalTargetBorder
	GoalTargetRandom
)
const allGoalTargetTypes = GoalTargetAttackUnit | GoalTargetSpecialUnit | GoalTargetCity | GoalTargetTradeRoute | GoalTargetImprovement | GoalTargetEndgame | GoalTargetUnexplored | GoalTargetSettleLand | GoalTargetSettleSea | GoalTargetGoodyHut | GoalTargetChokePoint | GoalTargetBorder | GoalTargetRandom

// GoalDecision never promotes absent intelligence to actual false/zero. Unknown
// invalidity is NOT proof of validity or permission to execute an ordinary order.
type GoalDecision struct{ Value, Known bool }

// GoalTargetObservation contains only authorized CURRENT target predicates.
// Last-seen/estimated foreign facts that cannot certify now must remain nil.
// CanSettle is source settlement-map eligibility, not complete order legality.
// No canonical pool lookup is available to this observer-only algorithm.
type GoalTargetObservation struct {
	Types           GoalTargetType
	TargetOwnerSelf bool
	ArmyExists      *bool
	// A visible live member can prove nonempty without an exact foreign census.
	ArmyNonempty                                                  *bool
	ArmyCount                                                     *int64
	CityExists, CityOwnerSelf                                     *bool
	EndgamePresent, Explored, CanSettle, CityOnCell, GoodyPresent *bool
}

func goalFact(value *bool, invert bool) GoalDecision {
	if value == nil {
		return GoalDecision{}
	}
	return GoalDecision{Value: *value != invert, Known: true}
}
func goalOr(left, right GoalDecision) GoalDecision {
	if left.Known && left.Value || right.Known && right.Value {
		return GoalDecision{Value: true, Known: true}
	}
	if left.Known && right.Known {
		return GoalDecision{Known: true}
	}
	return GoalDecision{}
}

// AssessGoalInvalidity ports ordered CTPGoal::Get_Invalid branches. AI-001
// replaces hidden unit/city pools, exploration/settlement cells and huts with
// explicitly supplied authorized facts; unavailable facts do not delete goals.
func AssessGoalInvalidity(ctx context.Context, facts GoalTargetObservation) (GoalDecision, error) {
	if err := scheduleContext(ctx); err != nil {
		return GoalDecision{}, err
	}
	if facts.Types&^allGoalTargetTypes != 0 || facts.ArmyCount != nil && (*facts.ArmyCount < 0 || *facts.ArmyCount > math.MaxInt32) {
		return GoalDecision{}, fmt.Errorf("invalid observer goal target flags/count")
	}
	if facts.ArmyExists != nil && !*facts.ArmyExists && (facts.ArmyCount != nil && *facts.ArmyCount != 0 || facts.ArmyNonempty != nil && *facts.ArmyNonempty) {
		return GoalDecision{}, fmt.Errorf("absent goal army has live members")
	}
	if facts.ArmyCount != nil && facts.ArmyNonempty != nil && (*facts.ArmyCount > 0) != *facts.ArmyNonempty {
		return GoalDecision{}, fmt.Errorf("goal army count/nonempty observations disagree")
	}
	if facts.Types&(GoalTargetAttackUnit|GoalTargetSpecialUnit) != 0 {
		absent := goalFact(facts.ArmyExists, true)
		if absent.Known && absent.Value {
			return absent, nil
		}
		if facts.ArmyNonempty != nil {
			return GoalDecision{Value: !*facts.ArmyNonempty, Known: true}, nil
		}
		if facts.ArmyCount != nil {
			return GoalDecision{Value: *facts.ArmyCount == 0, Known: true}, nil
		}
		return GoalDecision{}, nil
	}
	result := GoalDecision{Known: true}
	if facts.Types&(GoalTargetCity|GoalTargetTradeRoute|GoalTargetImprovement) != 0 {
		absent := goalFact(facts.CityExists, true)
		wrongOwner := goalFact(facts.CityOwnerSelf, facts.TargetOwnerSelf)
		result = goalOr(absent, wrongOwner)
		if result.Known && result.Value {
			return result, nil
		}
	}
	// These source families RETURN their predicate, even when another later
	// target-family bit is also set. Unknown earlier city invalidity still gates.
	if facts.Types&GoalTargetEndgame != 0 {
		return goalOr(result, goalFact(facts.EndgamePresent, true)), nil
	}
	if facts.Types&GoalTargetUnexplored != 0 {
		return goalOr(result, goalFact(facts.Explored, false)), nil
	}
	if facts.Types&(GoalTargetSettleLand|GoalTargetSettleSea) != 0 {
		result = goalOr(result, goalOr(goalFact(facts.CanSettle, true), goalFact(facts.CityOnCell, false)))
	}
	if facts.Types&GoalTargetGoodyHut != 0 {
		result = goalOr(result, goalFact(facts.GoodyPresent, true))
	}
	return result, nil
}

// AssessGoalRemoval is source Get_Removal_Time: invalid OR (pinned
// RemoveWhenComplete AND total completion). Neither unknown branch grants action
// authority. A known true reason may certify removal despite other uncertainty.
func AssessGoalRemoval(invalid, complete GoalDecision, removeWhenComplete bool) (GoalDecision, error) {
	if !invalid.Known && invalid.Value || !complete.Known && complete.Value {
		return GoalDecision{}, fmt.Errorf("unknown goal decision contains actual true")
	}
	if !removeWhenComplete {
		return invalid, nil
	}
	return goalOr(invalid, complete), nil
}
