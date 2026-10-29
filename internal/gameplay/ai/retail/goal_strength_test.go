package retail

import (
	"context"
	"reflect"
	"testing"
)

// CTPGoal::Compute_Needed_Troop_Flow / Squad_Strength::Set_Pos_Strength.
// Threat7 and force ratios2/3/4/5/.5 are literal fixed source inputs. Position
// attack/defense are deliberately reversed into desired defense/attack, not a
// target strength copy. No RNG or global unit pool is supplied.
func TestNeededGoalStrengthOrderedTargetBranchesAndForceMatching(t *testing.T) {
	threat := int32(7)
	position := GoalStrengthObservation{Known: true, Strength: Strength{Agents: 2, Attack: 11, Defense: 13, Ranged: 17, Value: 19, Transport: 3, Defenders: 1, RangedUnits: 1, LandBombard: 2, WaterBombard: 3, AirBombard: 4}}
	base := GoalStrengthPolicy{Force: ForceMatch{Attack: 2, Defense: 3, Ranged: 4, Bombard: 5, Value: .5}, OffensiveGarrison: 2, DefensiveGarrison: 3, RangedGarrison: 4}
	cases := []struct {
		name    string
		targets GoalTargetType
		self    bool
		want    Strength
	}{
		{"choke before other flags", GoalTargetChokePoint | GoalTargetCity | GoalTargetImprovement, true, Strength{Agents: 1, Attack: 14}},
		{"route before endgame", GoalTargetTradeRoute | GoalTargetEndgame, true, Strength{Agents: 1}},
		{"improvement", GoalTargetImprovement, false, Strength{Agents: 1}},
		{"own endgame", GoalTargetEndgame, true, Strength{Agents: 1, Defense: 21}},
		{"foreign endgame", GoalTargetEndgame, false, Strength{Agents: 1, Attack: 14}},
		{"own city", GoalTargetCity, true, Strength{Agents: 1, Defense: 21, Defenders: 5, RangedUnits: 4}},
		{"border before settle", GoalTargetBorder | GoalTargetSettleLand, false, Strength{Agents: 1, Attack: 14, Defense: 21}},
		{"settle land", GoalTargetSettleLand, false, Strength{Agents: 1}},
		{"settle sea", GoalTargetSettleSea, false, Strength{Agents: 1}},
		{"foreign city position", GoalTargetCity, false, Strength{Agents: 2, Attack: 26, Defense: 33, Ranged: 68, Value: 9.5, Defenders: 1, RangedUnits: 1, LandBombard: 10, WaterBombard: 15, AirBombard: 20}},
		{"unexplored position", GoalTargetUnexplored, false, Strength{Agents: 2, Attack: 26, Defense: 33, Ranged: 68, Value: 9.5, Defenders: 1, RangedUnits: 1, LandBombard: 10, WaterBombard: 15, AirBombard: 20}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			policy := base
			policy.Targets = tc.targets
			policy.TargetOwnerSelf = tc.self
			got, err := ComputeNeededGoalStrength(context.Background(), policy, GoalStrengthFacts{Threat: &threat, Position: position})
			if err != nil || !got.Known || got.Estimated || got.Strength != tc.want {
				t.Fatalf("needed force=%+v err=%v want=%+v", got, err, tc.want)
			}
		})
	}
}
func TestNeededGoalStrengthKnowledgeNeverSatisfiedAndCommittedTransport(t *testing.T) {
	policy := GoalStrengthPolicy{Targets: GoalTargetAttackUnit, Force: ForceMatch{Attack: 1, Defense: 1, Ranged: 1, Bombard: 1, Value: 1}, NeverSatisfied: true}
	position := GoalStrengthObservation{Known: true, Estimated: true, Strength: Strength{Agents: 2, Attack: 11, Defense: 13, Transport: 3}}
	facts := GoalStrengthFacts{Position: position, CommittedContinents: []GoalContinentRelation{{Different: true, Known: true}}}
	got, err := ComputeNeededGoalStrength(context.Background(), policy, facts)
	if err != nil || !got.Known || !got.Estimated || got.Strength.Agents != 9999 || got.Strength.Transport != 3 || got.Strength.Attack != 13 || got.Strength.Defense != 11 {
		t.Fatalf("never-satisfied/transport/observed estimate=%+v %v", got, err)
	}
	facts.CommittedContinents = []GoalContinentRelation{{Known: true}}
	got, err = ComputeNeededGoalStrength(context.Background(), policy, facts)
	if err != nil || !got.Known || got.Strength.Transport != 0 {
		t.Fatal("same-continent committed agents retained transport demand")
	}
	facts.CommittedContinents = []GoalContinentRelation{{}}
	got, err = ComputeNeededGoalStrength(context.Background(), policy, facts)
	if err != nil || got.Known {
		t.Fatal("unknown continent inferred no transport need")
	}
	facts.CommittedContinents = append(facts.CommittedContinents, GoalContinentRelation{Different: true, Known: true})
	got, err = ComputeNeededGoalStrength(context.Background(), policy, facts)
	if err != nil || !got.Known || got.Strength.Transport != 3 {
		t.Fatal("independent known different continent could not retain transport")
	}
	got, err = ComputeNeededGoalStrength(context.Background(), policy, GoalStrengthFacts{})
	if err != nil || got.Known {
		t.Fatal("unknown target position strength inferred an empty army")
	}
	policy.NeverSatisfied = false
	got, err = ComputeNeededGoalStrength(context.Background(), policy, GoalStrengthFacts{Position: GoalStrengthObservation{Known: true}})
	if err != nil || !got.Known || got.Strength != (Strength{Agents: 1}) {
		t.Fatal("known empty target omitted source one-agent floor")
	}
	policy.Targets = GoalTargetSettleLand
	got, err = ComputeNeededGoalStrength(context.Background(), policy, GoalStrengthFacts{})
	if err != nil || !got.Known || got.Strength != (Strength{Agents: 1}) {
		t.Fatal("settlement invented dependence on hidden target threat/army")
	}
	before := append([]GoalContinentRelation(nil), facts.CommittedContinents...)
	_, _ = ComputeNeededGoalStrength(context.Background(), policy, facts)
	if !reflect.DeepEqual(before, facts.CommittedContinents) {
		t.Fatal("strength evaluation mutated observer facts")
	}
}
