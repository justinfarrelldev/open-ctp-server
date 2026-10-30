package retail

import (
	"context"
	"fmt"
)

// These are this actor's treaty clocks, not a census of other players' wars.
// Duration -1 is explicit no agreement; nil is unavailable, never no war.
type FirstWarClock struct {
	PartnerOrdinal int
	Exists         GoalDecision
	Duration       *int64
}
type FirstWarFacts struct {
	SelfOrdinal int
	Complete    bool
	Clocks      []FirstWarClock
}

// AssessFirstTurnOfWar ports Diplomat::FirstTurnOfWar's ANY-old-war suppression.
// An independently known old war proves false despite missing other clocks.
// A new war proves true only after every relevant own clock is accounted for.
func AssessFirstTurnOfWar(ctx context.Context, facts FirstWarFacts) (GoalDecision, error) {
	if err := scheduleContext(ctx); err != nil {
		return GoalDecision{}, err
	}
	if facts.SelfOrdinal < 0 || facts.SelfOrdinal >= MaxGoalStrengthRelations || len(facts.Clocks) > MaxGoalStrengthRelations {
		return GoalDecision{}, fmt.Errorf("invalid/unbounded own first-war frame")
	}
	unknown := !facts.Complete
	durations := make([]*int64, 0, len(facts.Clocks))
	seen := make(map[int]bool, len(facts.Clocks))
	for _, clock := range facts.Clocks {
		if err := ctx.Err(); err != nil {
			return GoalDecision{}, err
		}
		if clock.PartnerOrdinal < 0 || clock.PartnerOrdinal >= MaxGoalStrengthRelations || seen[clock.PartnerOrdinal] {
			return GoalDecision{}, fmt.Errorf("invalid/duplicate first-war player slot")
		}
		seen[clock.PartnerOrdinal] = true
		if clock.PartnerOrdinal == 0 || clock.PartnerOrdinal == facts.SelfOrdinal {
			continue
		}
		if !clock.Exists.Known {
			if clock.Exists.Value {
				return GoalDecision{}, fmt.Errorf("unknown first-war player existence has truth")
			}
			unknown = true
			continue
		}
		if !clock.Exists.Value {
			continue
		}
		durations = append(durations, clock.Duration)
	}
	return AssessOwnFirstWarDurations(ctx, !unknown, durations)
}

// AssessOwnFirstWarDurations consumes an already identity-filtered COMPLETE own
// edge roster. It requires no fabricated native player ordinals. Nil dates stay
// unknown and a known older war still independently proves false.
func AssessOwnFirstWarDurations(ctx context.Context, complete bool, durations []*int64) (GoalDecision, error) {
	if err := scheduleContext(ctx); err != nil {
		return GoalDecision{}, err
	}
	if len(durations) > MaxGoalStrengthRelations {
		return GoalDecision{}, fmt.Errorf("unbounded own war clocks")
	}
	unknown := !complete
	fresh, older := false, false
	for _, duration := range durations {
		if err := ctx.Err(); err != nil {
			return GoalDecision{}, err
		}
		if duration == nil {
			unknown = true
			continue
		}
		if *duration < -1 {
			return GoalDecision{}, fmt.Errorf("invalid own war-agreement duration")
		}
		older = older || *duration > 1
		fresh = fresh || *duration == 1
	}
	if older {
		return GoalDecision{Known: true}, nil
	}
	if unknown {
		return GoalDecision{}, nil
	}
	return GoalDecision{Value: fresh, Known: true}, ctx.Err()
}
