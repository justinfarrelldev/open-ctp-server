package retail

import (
	"context"
	"fmt"
	"math"
)

// Keep ALL original target bits even where only a subset has explicit source
// completion cases. Dropping an unrelated bit could turn a compound mask into
// an exact switch case and change native completion/ordinary target semantics.
type GoalOrderTarget uint16

const (
	GoalOrderEnemyArmy GoalOrderTarget = 1 << iota
	GoalOrderEnemySpecialUnit
	GoalOrderEnemySettler
	GoalOrderEnemyTradeUnit
	GoalOrderAttackPosition
	GoalOrderTradeRoute
	GoalOrderTerrainImprovement
	GoalOrderNone
	GoalOrderEnemyCity
	GoalOrderOwnCity
	GoalOrderMovePosition
	GoalOrderTransport
	GoalOrderAdjacentPosition
)
const allGoalOrderTargets = GoalOrderEnemyArmy | GoalOrderEnemySpecialUnit | GoalOrderEnemySettler | GoalOrderEnemyTradeUnit | GoalOrderAttackPosition | GoalOrderTradeRoute | GoalOrderTerrainImprovement | GoalOrderNone | GoalOrderEnemyCity | GoalOrderOwnCity | GoalOrderMovePosition | GoalOrderTransport | GoalOrderAdjacentPosition

type GoalActionCheck uint16

const (
	GoalActionPlantNuke GoalActionCheck = 1 << iota
	GoalActionReformCity
	GoalActionSueFranchise
	GoalActionEstablishEmbassy
	GoalActionCreateFranchise
	GoalActionBioTerror
	GoalActionNanoInfect
	GoalActionConvertCity
	GoalActionInterceptTrade
	GoalActionInciteRevolution
	GoalActionNukeCity
)
const allGoalActionChecks = GoalActionPlantNuke | GoalActionReformCity | GoalActionSueFranchise | GoalActionEstablishEmbassy | GoalActionCreateFranchise | GoalActionBioTerror | GoalActionNanoInfect | GoalActionConvertCity | GoalActionInterceptTrade | GoalActionInciteRevolution | GoalActionNukeCity

type GoalCompletionPolicy struct {
	Targets                             GoalTargetType
	OrderTarget                         GoalOrderTarget
	Actions                             GoalActionCheck
	ProtectionWonder, AvoidWatchfulCity bool
	ArmyTargetReference                 bool
	GoldCost                            int64
}

// Every nullable predicate is an authorized CURRENT observation, actor-owned
// state/cache or normal order-admission projection. Nil is unavailable, not zero.
// Predicates are deliberately not foreign city/army canonical pointers.
type GoalCompletionObservation struct {
	Invalid                                                                 GoalDecision
	Diplomacy                                                               DiplomaticDecision // AssessGoalDiplomacyCompletion, not raw regard
	ProtectedFromActor, EntryAllowed                                        *bool
	ArmyInCity, ArmySpecial, ArmyVisible, ArmyHasAttack                     *bool
	CellOccupied, TargetArmySelf, TradeSourcesAvailable, ImprovementPresent *bool
	Gold                                                                    *int64
	Watchful, ChokeArmySelf, Satisfied, ArmiesAtGoal                        *bool
	HasNukeAdvance, OwnsTargetCell, TargetLegal, ExpellableVisibleTarget    *bool
	TargetConverted, TargetFranchised, Embassy, FranchiseOurs               *bool
	BioInfected, NanoInfected, ConvertedToSelf                              *bool
	InciteCostAvailable                                                     *bool
	InciteCost                                                              *int64
	NuclearTargetReserved                                                   *bool
}

func completionFact(value *bool, invert bool) DiplomaticDecision {
	decision := diplomaticBoolean(value)
	if invert {
		return diplomaticNot(decision)
	}
	return decision
}

// AssessGoalCompletion ports CTPGoal::Get_Totally_Complete without reading a
// canonical world. AI-029/030 exclude reversed franchise/expel completion. The
// result does not execute, certify an ordinary command, or fabricate unknowns.
func AssessGoalCompletion(ctx context.Context, policy GoalCompletionPolicy, facts GoalCompletionObservation) (DiplomaticDecision, error) {
	if err := scheduleContext(ctx); err != nil {
		return DiplomaticDecision{}, err
	}
	if policy.Targets&^allGoalTargetTypes != 0 || policy.OrderTarget&^allGoalOrderTargets != 0 || policy.Actions&^allGoalActionChecks != 0 || policy.GoldCost < 0 || policy.GoldCost > math.MaxInt32 || facts.InciteCost != nil && *facts.InciteCost < 0 || !facts.Invalid.Known && facts.Invalid.Value || !facts.Diplomacy.Known && (facts.Diplomacy.Value || facts.Diplomacy.Estimated) {
		return DiplomaticDecision{}, fmt.Errorf("invalid goal completion policy/observation")
	}
	early := DiplomaticDecision{Value: facts.Invalid.Value, Known: facts.Invalid.Known}
	if policy.ProtectionWonder {
		early = diplomaticOr(early, completionFact(facts.ProtectedFromActor, false))
	}
	early = diplomaticOr(early, completionFact(facts.EntryAllowed, true))
	if policy.Targets&(GoalTargetAttackUnit|GoalTargetSpecialUnit) != 0 {
		invisibleSpecial := diplomaticAnd(completionFact(facts.ArmySpecial, false), completionFact(facts.ArmyVisible, true))
		early = diplomaticOr(early, completionFact(facts.ArmyInCity, false), invisibleSpecial)
	}
	if policy.Targets&GoalTargetSpecialUnit != 0 && policy.Targets&GoalTargetAttackUnit == 0 {
		early = diplomaticOr(early, completionFact(facts.ArmyHasAttack, false))
	}
	if policy.Targets&GoalTargetUnexplored != 0 {
		early = diplomaticOr(early, completionFact(facts.CellOccupied, false))
	}
	early = diplomaticOr(early, facts.Diplomacy)
	switch policy.OrderTarget {
	case GoalOrderEnemyArmy, GoalOrderEnemySpecialUnit, GoalOrderEnemySettler, GoalOrderEnemyTradeUnit, GoalOrderAttackPosition:
		if policy.ArmyTargetReference {
			early = diplomaticOr(early, completionFact(facts.TargetArmySelf, false))
		}
	case GoalOrderTradeRoute:
		early = diplomaticOr(early, completionFact(facts.TradeSourcesAvailable, true))
	case GoalOrderTerrainImprovement:
		early = diplomaticOr(early, completionFact(facts.ImprovementPresent, true))
	}
	affordable := diplomaticNumber(facts.Gold, func(gold int64) bool { return gold >= policy.GoldCost }, false)
	early = diplomaticOr(early, diplomaticNot(affordable))
	if policy.AvoidWatchfulCity {
		early = diplomaticOr(early, completionFact(facts.Watchful, false))
	}
	late := goalActionCompletion(policy, facts)
	if policy.Targets&GoalTargetChokePoint != 0 {
		atGoal := diplomaticAnd(completionFact(facts.Satisfied, false), completionFact(facts.ArmiesAtGoal, false))
		// Source returns FALSE immediately for another owner's choke-point army,
		// before all the later action checks. Earlier completion reasons still win.
		late = diplomaticAnd(completionFact(facts.ChokeArmySelf, false), diplomaticOr(atGoal, late))
	}
	return diplomaticOr(early, late), nil
}
func goalActionCompletion(policy GoalCompletionPolicy, facts GoalCompletionObservation) DiplomaticDecision {
	result := diplomaticKnown(false)
	if policy.Actions&GoalActionPlantNuke != 0 {
		result = diplomaticOr(result, completionFact(facts.HasNukeAdvance, true))
	}
	if policy.OrderTarget&GoalOrderEnemySpecialUnit != 0 {
		result = diplomaticOr(result, completionFact(facts.OwnsTargetCell, true))
	}
	if policy.OrderTarget&(GoalOrderTerrainImprovement|GoalOrderTradeRoute) == 0 {
		result = diplomaticOr(result, completionFact(facts.TargetLegal, true))
	}
	if policy.OrderTarget&GoalOrderEnemySpecialUnit != 0 && policy.ArmyTargetReference {
		// AI-030: visible positive expellability is permission to KEEP the goal,
		// not evidence it is complete. Do not recreate the missing army member.
		result = diplomaticOr(result, completionFact(facts.ExpellableVisibleTarget, true))
	}
	for _, check := range []struct {
		flag   GoalActionCheck
		fact   *bool
		invert bool
	}{
		{GoalActionReformCity, facts.TargetConverted, true}, {GoalActionSueFranchise, facts.TargetFranchised, true}, {GoalActionEstablishEmbassy, facts.Embassy, false},
		// AI-029: actor franchise success/ownership, NOT <=0 remaining turns.
		{GoalActionCreateFranchise, facts.FranchiseOurs, false},
		{GoalActionBioTerror, facts.BioInfected, false}, {GoalActionNanoInfect, facts.NanoInfected, false}, {GoalActionConvertCity, facts.ConvertedToSelf, false},
		{GoalActionInterceptTrade, facts.TradeSourcesAvailable, true}, {GoalActionNukeCity, facts.NuclearTargetReserved, false},
	} {
		if policy.Actions&check.flag != 0 {
			result = diplomaticOr(result, completionFact(check.fact, check.invert))
		}
	}
	if policy.Actions&GoalActionInciteRevolution != 0 {
		expensive := DiplomaticDecision{}
		if facts.InciteCost != nil {
			expensive = diplomaticNumber(facts.Gold, func(gold int64) bool { return *facts.InciteCost > gold }, false)
		}
		result = diplomaticOr(result, diplomaticAnd(completionFact(facts.InciteCostAvailable, false), expensive))
	}
	return result
}
