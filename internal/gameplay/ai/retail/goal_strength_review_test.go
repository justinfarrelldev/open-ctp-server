package retail

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestNeededGoalStrengthRejectsGarrisonOverflowEvenWithUnknownThreat(t *testing.T) {
	policy := GoalStrengthPolicy{Targets: GoalTargetCity, TargetOwnerSelf: true, OffensiveGarrison: math.MaxInt32, DefensiveGarrison: 1, Force: ForceMatch{Attack: 1, Defense: 1}}
	if _, err := ComputeNeededGoalStrength(context.Background(), policy, GoalStrengthFacts{}); err == nil {
		t.Fatal("malformed source garrison sum was hidden by missing threat instead of rejected")
	}
}
func TestNeededGoalStrengthConfidenceWideCountsAndAdmission(t *testing.T) {
	ctx := context.Background()
	unit := ForceMatch{Attack: 1, Defense: 1, Ranged: 1, Bombard: 1, Value: 1}
	policy := GoalStrengthPolicy{Targets: GoalTargetAttackUnit, Force: unit}
	facts := GoalStrengthFacts{Position: GoalStrengthObservation{Known: true, Strength: Strength{Agents: 1, Transport: 2}}, CommittedContinents: []GoalContinentRelation{{}, {Known: true, Different: true, Estimated: true}, {Known: true, Different: true}}}
	got, err := ComputeNeededGoalStrength(ctx, policy, facts)
	if err != nil || !got.Known || got.Estimated || got.Strength.Transport != 2 {
		t.Fatal("exact independent continent reason tainted by irrelevant estimates/unknowns")
	}
	facts.CommittedContinents = []GoalContinentRelation{{Known: true, Estimated: true}}
	got, err = ComputeNeededGoalStrength(ctx, policy, facts)
	if err != nil || !got.Known || !got.Estimated || got.Strength.Transport != 0 {
		t.Fatal("estimated all-same continent removal lost confidence label")
	}
	threat := int32(0)
	wide := GoalStrengthPolicy{Targets: GoalTargetCity, TargetOwnerSelf: true, Force: unit, OffensiveGarrison: 32768, DefensiveGarrison: 32768, RangedGarrison: 65536}
	got, err = ComputeNeededGoalStrength(ctx, wide, GoalStrengthFacts{Threat: &threat, ThreatEstimated: true})
	if err != nil || !got.Known || !got.Estimated || got.Strength.Defenders != 65536 || got.Strength.RangedUnits != 65536 {
		t.Fatal("known zero threat or wide garrison counters narrowed to signed16")
	}
	for _, bad := range []GoalStrengthFacts{{ThreatEstimated: true}, {Position: GoalStrengthObservation{Estimated: true}}, {Position: GoalStrengthObservation{Strength: Strength{Agents: 1}}}, {Position: GoalStrengthObservation{Known: true, Strength: Strength{Attack: 1}}}, {CommittedContinents: []GoalContinentRelation{{Different: true}}}, {CommittedContinents: make([]GoalContinentRelation, MaxGoalStrengthRelations+1)}} {
		if _, err := ComputeNeededGoalStrength(ctx, policy, bad); err == nil {
			t.Fatal("malformed/oversized/unknown physical strength observation admitted")
		}
	}
	overflow := GoalStrengthFacts{Position: GoalStrengthObservation{Known: true, Strength: Strength{Agents: 1, Defense: math.MaxFloat64}}}
	policy.Force.Attack = 2
	if _, err := ComputeNeededGoalStrength(ctx, policy, overflow); err == nil {
		t.Fatal("needed-force multiplication overflow retained")
	}
	if _, err := ComputeNeededGoalStrength(nil, policy, facts); err == nil {
		t.Fatal("nil context admitted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ComputeNeededGoalStrength(cancelled, policy, facts); !errors.Is(err, context.Canceled) {
		t.Fatal("required goal-force cancellation ignored")
	}
}
