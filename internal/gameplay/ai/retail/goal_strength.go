package retail

import (
	"context"
	"fmt"
	"math"
)

const MaxGoalStrengthRelations = 1 << 16

// TargetOwnerSelf is the pinned goal OWNER MASK, not a hidden/current owner
// lookup. Garrison counts and force ratios come from the active source strategy.
type GoalStrengthPolicy struct {
	Targets                                              GoalTargetType
	TargetOwnerSelf, NeverSatisfied                      bool
	Force                                                ForceMatch
	OffensiveGarrison, DefensiveGarrison, RangedGarrison int64
}

type goalForceBranch uint8

const (
	goalForceBaseline goalForceBranch = iota
	goalForceChoke
	goalForceEndgame
	goalForceCity
	goalForceBorder
	goalForcePosition
)

func (p GoalStrengthPolicy) branch() goalForceBranch {
	switch {
	case p.Targets&GoalTargetChokePoint != 0:
		return goalForceChoke
	case p.Targets&(GoalTargetImprovement|GoalTargetTradeRoute) != 0:
		return goalForceBaseline
	case p.Targets&GoalTargetEndgame != 0:
		return goalForceEndgame
	case p.Targets&GoalTargetCity != 0 && p.TargetOwnerSelf:
		return goalForceCity
	case p.Targets&GoalTargetBorder != 0:
		return goalForceBorder
	case p.Targets&(GoalTargetSettleLand|GoalTargetSettleSea) != 0:
		return goalForceBaseline
	default:
		return goalForcePosition
	}
}

// RequiresGarrison shares the ordered own-city source branch with execution;
// earlier families do not consume optional getters even with a City bit.
func (p GoalStrengthPolicy) RequiresGarrison() bool { return p.branch() == goalForceCity }

// Position input is authorized ACTUAL position strength (before swapping enemy
// attack/defense into required defense/attack). Known zero means observed empty.
// Foreign type/health/modifier estimates remain explicitly labelled.
type GoalStrengthObservation struct {
	Strength         Strength
	Known, Estimated bool
}
type GoalContinentRelation struct{ Different, Known, Estimated bool }
type GoalStrengthFacts struct {
	Threat              *int32
	ThreatEstimated     bool
	Position            GoalStrengthObservation
	CommittedContinents []GoalContinentRelation
}

func validateGoalStrengthFacts(ctx context.Context, policy GoalStrengthPolicy, facts GoalStrengthFacts) error {
	if err := scheduleContext(ctx); err != nil {
		return err
	}
	if policy.Targets&^allGoalTargetTypes != 0 || !finite(policy.Force.Attack, policy.Force.Defense, policy.Force.Ranged, policy.Force.Bombard, policy.Force.Value) || policy.OffensiveGarrison < 0 || policy.DefensiveGarrison < 0 || policy.RangedGarrison < 0 || policy.OffensiveGarrison > math.MaxInt32 || policy.DefensiveGarrison > math.MaxInt32 || policy.RangedGarrison > math.MaxInt32 || len(facts.CommittedContinents) > MaxGoalStrengthRelations {
		return fmt.Errorf("invalid/unbounded required goal force policy")
	}
	if policy.RequiresGarrison() && policy.OffensiveGarrison+policy.DefensiveGarrison > math.MaxInt32 {
		return fmt.Errorf("required goal garrison sum exceeds checked count bound")
	}
	if facts.Threat == nil && facts.ThreatEstimated {
		return fmt.Errorf("unknown threat cannot be an estimate")
	}
	position := facts.Position
	if !position.Known && (position.Estimated || position.Strength != (Strength{})) || !position.Strength.valid() || position.Strength.Agents < 0 || position.Strength.Transport < 0 || position.Strength.Defenders < 0 || position.Strength.RangedUnits < 0 || position.Strength.Agents == 0 && position.Strength != (Strength{}) {
		return fmt.Errorf("invalid/mislabeled observed position strength")
	}
	for _, relation := range facts.CommittedContinents {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !relation.Known && (relation.Different || relation.Estimated) {
			return fmt.Errorf("unknown continent relation has a truth/estimate")
		}
	}
	return nil
}

// ComputeNeededGoalStrength ports ordered CTPGoal::Compute_Needed_Troop_Flow
// using only supplied observer facts. AI-001 excludes canonical hidden pools;
// AI-008 retains checked wide counts instead of source signed16 wrapping.
func ComputeNeededGoalStrength(ctx context.Context, policy GoalStrengthPolicy, facts GoalStrengthFacts) (GoalStrengthObservation, error) {
	if err := validateGoalStrengthFacts(ctx, policy, facts); err != nil {
		return GoalStrengthObservation{}, err
	}
	needed := Strength{Agents: 1}
	estimated := false
	branch := policy.branch()
	switch branch {
	case goalForcePosition:
		if !facts.Position.Known {
			return GoalStrengthObservation{}, nil
		}
		needed = facts.Position.Strength
		estimated = facts.Position.Estimated
		if needed.Agents == 0 {
			needed.Agents = 1
		}
		needed.Attack, needed.Defense = needed.Defense, needed.Attack
	case goalForceChoke, goalForceEndgame, goalForceCity, goalForceBorder:
		if facts.Threat == nil {
			return GoalStrengthObservation{}, nil
		}
		threat := float64(*facts.Threat)
		estimated = facts.ThreatEstimated
		switch branch {
		case goalForceChoke:
			needed.Attack = threat
		case goalForceEndgame:
			if policy.TargetOwnerSelf {
				needed.Defense = threat
			} else {
				needed.Attack = threat
			}
		case goalForceCity:
			needed.Defense = threat
			needed.Defenders = policy.OffensiveGarrison + policy.DefensiveGarrison
			needed.RangedUnits = policy.RangedGarrison
		case goalForceBorder:
			needed.Attack = threat
			needed.Defense = threat
		}
	}
	var err error
	needed, err = needed.Scale(policy.Force)
	if err != nil {
		return GoalStrengthObservation{}, err
	}
	if policy.NeverSatisfied {
		needed.Agents = 9999
	}
	if needed.Transport > 0 {
		// The source starts false, so an empty committed-agent list clears demand.
		// A known different continent can independently prove retention; unknown
		// relations may not become an all-same assertion or remove needed slots.
		different, exactDifferent, unknown, estimatedSame := false, false, false, false
		for _, relation := range facts.CommittedContinents {
			if err := ctx.Err(); err != nil {
				return GoalStrengthObservation{}, err
			}
			if !relation.Known {
				unknown = true
				continue
			}
			if relation.Different {
				different = true
				exactDifferent = exactDifferent || !relation.Estimated
			} else {
				estimatedSame = estimatedSame || relation.Estimated
			}
		}
		if different {
			estimated = estimated || !exactDifferent
		} else {
			if unknown {
				return GoalStrengthObservation{}, nil
			}
			needed.Transport = 0
			estimated = estimated || estimatedSame
		}
	}
	if err := ctx.Err(); err != nil {
		return GoalStrengthObservation{}, err
	}
	return GoalStrengthObservation{Strength: needed, Known: true, Estimated: estimated}, nil
}
