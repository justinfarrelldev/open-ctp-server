package retail

import (
	"context"
	"fmt"
	"math"
)

// NativeArmyFuelCeiling is CalcRemainingFuel's initial minimum for remaining
// and above-half raw movement points. It is not a resource grant or max fuel.
const NativeArmyFuelCeiling int64 = 1_000_000

// GoalOrderTest retains all native ArmyData.h capability-test outcomes. A bid
// pass is NOT ordinary command permission, and lacks-gold/movement can pass.
type GoalOrderTest uint8

const (
	GoalOrderOK GoalOrderTest = iota
	GoalOrderIllegal
	GoalOrderLacksGold
	GoalOrderNeedsTarget
	GoalOrderInvalidTarget
	GoalOrderNoMovement
)

type GoalBidPretestPolicy struct{ RequireBombardTarget, RequireLand bool }

// Facts are certified current actor/public predicates. Unsupported or estimated
// target legality stays nil, not an assertion that an ordinary order can run.
// FuelLimited is the GetMinFuel/NoFuelThenCrash sentinel predicate, not merely
// presence of a fuel field. RemainingFuel is the own minimum raw fuel before the
// CalcRemainingFuel million-point ceiling; RefuelDistance is integer tiles,
// with -1 meaning a KNOWN absence, not missing intelligence.
type GoalBidPretestFacts struct {
	FuelLimited                                    *bool
	RemainingFuel                                  *int64
	TargetSquaredDistance                          *float64
	RefuelDistance                                 *int64
	CanBombardTarget                               *bool
	Transports, MaximumCargoSlots, EmptyCargoSlots *int64
	HasCargo                                       *bool
	NeededTransport, CommittedTransport            int64
	CargoOrderTest                                 *GoalOrderTest
	MovementLandOrMountain, MovementAir            *bool
	CanNukeCity, TargetOwnerSelf, CityOnCell       *bool
	UnitOrderTest                                  *GoalOrderTest
	// Exact source rejection predicates may be known even when the enum is not.
	UnitOrderBidPass, CargoOrderBidPass *bool
	CanEnterTarget                      *bool
}

func goalAnd(left, right GoalDecision) GoalDecision {
	if left.Known && !left.Value || right.Known && !right.Value {
		return GoalDecision{Known: true}
	}
	if left.Known && right.Known {
		return GoalDecision{Value: true, Known: true}
	}
	return GoalDecision{}
}
func goalChoice(condition, yes, no GoalDecision) GoalDecision {
	if condition.Known {
		if condition.Value {
			return yes
		}
		return no
	}
	if yes.Known && no.Known && yes.Value == no.Value {
		return yes
	}
	return GoalDecision{}
}
func goalPositive(value *int64) GoalDecision {
	if value == nil {
		return GoalDecision{}
	}
	return GoalDecision{Value: *value > 0, Known: true}
}
func goalLess(left, right *int64) GoalDecision {
	if left == nil || right == nil {
		return GoalDecision{}
	}
	return GoalDecision{Value: *left < *right, Known: true}
}
func goalOrderPass(value *GoalOrderTest, cargo bool) GoalDecision {
	if value == nil {
		return GoalDecision{}
	}
	return GoalDecision{Value: *value != GoalOrderIllegal && (!cargo || *value != GoalOrderInvalidTarget), Known: true}
}
func goalOrderBidPass(value *GoalOrderTest, proof *bool, cargo bool) GoalDecision {
	if proof != nil {
		return GoalDecision{Value: *proof, Known: true}
	}
	return goalOrderPass(value, cargo)
}
func validateGoalBidFacts(ctx context.Context, facts GoalBidPretestFacts) error {
	if err := scheduleContext(ctx); err != nil {
		return err
	}
	for _, count := range []*int64{facts.RemainingFuel, facts.Transports, facts.MaximumCargoSlots, facts.EmptyCargoSlots} {
		if count != nil && (*count < 0 || *count > math.MaxInt32) {
			return fmt.Errorf("invalid own fuel/cargo pretest count")
		}
	}
	if facts.NeededTransport < 0 || facts.CommittedTransport < 0 || facts.NeededTransport > math.MaxInt32 || facts.CommittedTransport > math.MaxInt32 || facts.RefuelDistance != nil && (*facts.RefuelDistance < -1 || *facts.RefuelDistance > math.MaxInt32) {
		return fmt.Errorf("invalid needed/refuel pretest distance/count")
	}
	if facts.TargetSquaredDistance != nil && (!finite(*facts.TargetSquaredDistance) || *facts.TargetSquaredDistance < 0 || math.Sqrt(*facts.TargetSquaredDistance) > math.MaxInt32) {
		return fmt.Errorf("invalid/overflowing public bid distance")
	}
	if facts.Transports != nil && *facts.Transports == 0 && (facts.HasCargo != nil && *facts.HasCargo || facts.EmptyCargoSlots != nil && *facts.EmptyCargoSlots > 0) {
		return fmt.Errorf("known no transports has cargo/slots")
	}
	if facts.MaximumCargoSlots != nil {
		maximum := *facts.MaximumCargoSlots
		if facts.Transports != nil && (maximum < *facts.Transports || *facts.Transports == 0 && maximum != 0) {
			return fmt.Errorf("cargo carrier/capacity observations disagree")
		}
		if facts.EmptyCargoSlots != nil {
			empty := *facts.EmptyCargoSlots
			if empty > maximum {
				return fmt.Errorf("empty cargo slots exceed capacity")
			}
			if facts.HasCargo != nil && *facts.HasCargo != (empty < maximum) {
				return fmt.Errorf("cargo presence/slot observations disagree")
			}
		}
	}
	for _, result := range []*GoalOrderTest{facts.CargoOrderTest, facts.UnitOrderTest} {
		if result != nil && *result > GoalOrderNoMovement {
			return fmt.Errorf("unsupported native unit/cargo order test")
		}
	}
	for _, check := range []struct {
		value *GoalOrderTest
		proof *bool
		cargo bool
	}{{facts.UnitOrderTest, facts.UnitOrderBidPass, false}, {facts.CargoOrderTest, facts.CargoOrderBidPass, true}} {
		if check.value != nil && check.proof != nil && goalOrderPass(check.value, check.cargo).Value != *check.proof {
			return fmt.Errorf("native order enum and bid predicate disagree")
		}
	}
	return nil
}
func goalLimitedFuelPass(facts GoalBidPretestFacts) GoalDecision {
	if facts.RefuelDistance != nil && *facts.RefuelDistance < 0 {
		return GoalDecision{Known: true}
	}
	if facts.RemainingFuel == nil || facts.TargetSquaredDistance == nil {
		return GoalDecision{}
	}
	// CalcRemainingFuel initializes its running minimum to 1,000,000; the
	// original k_MOVE_AIR_COST is 100.0. Positive division/casts truncate.
	remaining := min(*facts.RemainingFuel, NativeArmyFuelCeiling) / 100
	target := int64(math.Sqrt(*facts.TargetSquaredDistance))
	if remaining < target {
		return GoalDecision{Known: true}
	}
	if facts.RefuelDistance == nil {
		return GoalDecision{}
	}
	return GoalDecision{Value: remaining >= target+*facts.RefuelDistance, Known: true}
}

// AssessGoalBidPretest ports CTPGoal::Pretest_Bid's fuel/bombard/cargo/land/
// nuclear-reservation/TestOrder/CanEnter chronology without world/pool reads.
// AI-034 rejects known missing refuel destinations instead of subtracting -1.
// Ordinary commands remain authoritative for gold/movement/actual target rules.
func AssessGoalBidPretest(ctx context.Context, policy GoalBidPretestPolicy, facts GoalBidPretestFacts) (GoalDecision, error) {
	if err := validateGoalBidFacts(ctx, facts); err != nil {
		return GoalDecision{}, err
	}
	yes := GoalDecision{Value: true, Known: true}
	beforeCargo := goalChoice(goalFact(facts.FuelLimited, false), goalLimitedFuelPass(facts), yes)
	if policy.RequireBombardTarget {
		beforeCargo = goalAnd(beforeCargo, goalFact(facts.CanBombardTarget, false))
	}
	normal := yes
	if policy.RequireLand {
		normal = goalAnd(normal, goalAnd(goalFact(facts.MovementLandOrMountain, false), goalFact(facts.MovementAir, true)))
	}
	nuclearStaging := goalAnd(goalFact(facts.TargetOwnerSelf, false), goalFact(facts.CityOnCell, true))
	normal = goalAnd(normal, goalChoice(goalFact(facts.CanNukeCity, false), nuclearStaging, yes))
	normal = goalAnd(normal, goalOrderBidPass(facts.UnitOrderTest, facts.UnitOrderBidPass, false))
	normal = goalAnd(normal, goalFact(facts.CanEnterTarget, false))
	transports := goalPositive(facts.Transports)
	loaded := goalAnd(transports, goalOr(goalLess(facts.EmptyCargoSlots, facts.MaximumCargoSlots), goalFact(facts.HasCargo, false)))
	needed := GoalDecision{Value: facts.NeededTransport > facts.CommittedTransport, Known: true}
	emptyTransport := goalAnd(transports, needed)
	afterCargo := goalChoice(loaded, goalOrderBidPass(facts.CargoOrderTest, facts.CargoOrderBidPass, true), goalChoice(emptyTransport, yes, normal))
	if err := ctx.Err(); err != nil {
		return GoalDecision{}, err
	}
	return goalAnd(beforeCargo, afterCargo), nil
}
