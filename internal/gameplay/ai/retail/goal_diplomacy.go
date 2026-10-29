package retail

import (
	"context"
	"fmt"
)

type GoalOwnerMask uint8

const (
	GoalOwnerNeutral GoalOwnerMask = 1 << iota
	GoalOwnerColdEnemy
	GoalOwnerHotEnemy
	GoalOwnerAlly
	GoalOwnerNoContact
	GoalOwnerSelf
)
const allGoalOwnerMasks = GoalOwnerNeutral | GoalOwnerColdEnemy | GoalOwnerHotEnemy | GoalOwnerAlly | GoalOwnerNoContact | GoalOwnerSelf

// GoalDiplomacyPolicy comes from pinned goal and OWN personality records. Source
// flags are alternatives; NoContact is permission, not a required target state.
type GoalDiplomacyPolicy struct {
	Targets       GoalTargetType
	Owners        GoalOwnerMask
	GoodOrNeutral bool
}

// Applies is the public actor/target-owner relationship gate: nonbarbarian actor,
// nonbarbarian foreign target. Self/unowned/barbarian exemptions are known false;
// an unavailable target owner is nil. Effective is this actor's own cached state.
type GoalDiplomacyFacts struct {
	Applies, HasContact, Civilian *bool
	Effective                     EffectiveRegardFacts
}

// AssessGoalDiplomacyCompletion ports the owner/contact/regard/civilian portion
// of CTPGoal::Get_Totally_Complete. A true result completes this goal, not a war,
// treaty, target action or any authoritative world object.
func AssessGoalDiplomacyCompletion(ctx context.Context, policy GoalDiplomacyPolicy, facts GoalDiplomacyFacts) (DiplomaticDecision, error) {
	if err := scheduleContext(ctx); err != nil {
		return DiplomaticDecision{}, err
	}
	if policy.Targets&^allGoalTargetTypes != 0 || policy.Owners&^allGoalOwnerMasks != 0 {
		return DiplomaticDecision{}, fmt.Errorf("invalid goal diplomatic target/owner masks")
	}
	if facts.Applies != nil && !*facts.Applies {
		return diplomaticKnown(false), nil
	}
	noContact := diplomaticKnown(policy.Owners&GoalOwnerNoContact == 0)
	if facts.HasContact != nil && !*facts.HasContact {
		return diplomaticAnd(diplomaticBoolean(facts.Applies), noContact), nil
	}
	allowed := diplomaticKnown(false)
	tested := false
	for _, category := range []struct {
		mask      GoalOwnerMask
		threshold int64
	}{
		{GoalOwnerNeutral, DiplomaticNeutralRegard}, {GoalOwnerColdEnemy, DiplomaticColdwarRegard}, {GoalOwnerHotEnemy, DiplomaticHotwarRegard}, {GoalOwnerAlly, DiplomaticAlliedRegard},
	} {
		if policy.Owners&category.mask == 0 {
			continue
		}
		tested = true
		match, err := TestEffectiveRegard(ctx, category.threshold, facts.Effective)
		if err != nil {
			return DiplomaticDecision{}, err
		}
		allowed = diplomaticOr(allowed, match)
		if allowed.Known && allowed.Value {
			break
		}
	}
	if !tested {
		allowed = diplomaticKnown(true)
	}
	civilian := diplomaticKnown(false)
	if policy.Targets&(GoalTargetAttackUnit|GoalTargetSpecialUnit) != 0 && policy.GoodOrNeutral && policy.Owners&GoalOwnerHotEnemy != 0 {
		civilian = diplomaticBoolean(facts.Civilian)
	}
	contacted := diplomaticOr(civilian, diplomaticNot(allowed))
	result := diplomaticChoice(facts.HasContact, contacted, noContact)
	return diplomaticAnd(diplomaticBoolean(facts.Applies), result), nil
}
