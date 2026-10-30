package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func assessObservedFirstWar(ctx context.Context, player string, turn int, wars visibility.OwnWarProjection) (retail.GoalDecision, error) {
	if wars.Version != rules.OriginalWarHistoryVersion || turn < 0 || len(wars.Wars) > retail.MaxGoalStrengthRelations {
		return retail.GoalDecision{}, fmt.Errorf("invalid owned war timing profile/frame")
	}
	durations := make([]*int64, 0, len(wars.Wars))
	seen := make(map[string]bool, len(wars.Wars))
	for _, war := range wars.Wars {
		if err := ctx.Err(); err != nil {
			return retail.GoalDecision{}, err
		}
		if !ownObservationID(war.TargetPlayerID) || war.TargetPlayerID == player || seen[war.TargetPlayerID] {
			return retail.GoalDecision{}, fmt.Errorf("duplicate/self/invalid owned war target")
		}
		seen[war.TargetPlayerID] = true
		for _, date := range []*int{war.StartedTurn, war.LastEndedTurn} {
			if date != nil && (*date < 0 || *date > turn) {
				return retail.GoalDecision{}, fmt.Errorf("future/invalid observed own war date")
			}
		}
		if war.StartedTurn == nil {
			durations = append(durations, nil)
			continue
		}
		if war.LastEndedTurn != nil && *war.LastEndedTurn > *war.StartedTurn {
			return retail.GoalDecision{}, fmt.Errorf("current own war predates previous peace")
		}
		duration := int64(turn) - int64(*war.StartedTurn)
		durations = append(durations, &duration)
	}
	return retail.AssessOwnFirstWarDurations(ctx, wars.Complete, durations)
}

// ObserveGovernorFirstWarFromProjection consumes the actual OWNER-only current
// edge/date producer. No contact age, invented slot0/native ordinal or foreign
// census can fill a missing legacy declaration date.
func ObserveGovernorFirstWarFromProjection(ctx context.Context, input ControllerInput) (GovernorWarBoundary, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return GovernorWarBoundary{}, err
	}
	projection := input.Projection
	if projection.Rules.WarHistoryVersion == "" {
		if projection.Diplomacy != nil && projection.Diplomacy.OwnWars != nil {
			return GovernorWarBoundary{}, fmt.Errorf("unversioned own war projection")
		}
		return ObserveGovernorFirstWar(ctx, input, retail.FirstWarFacts{})
	}
	if projection.Rules.WarHistoryVersion != rules.OriginalWarHistoryVersion {
		return GovernorWarBoundary{}, fmt.Errorf("unsupported own war history pin")
	}
	if projection.Diplomacy == nil || projection.Diplomacy.OwnWars == nil {
		return ObserveGovernorFirstWar(ctx, input, retail.FirstWarFacts{})
	}
	decision, err := assessObservedFirstWar(ctx, projection.ViewerPlayerID, projection.Turn, *projection.Diplomacy.OwnWars)
	if err != nil {
		return GovernorWarBoundary{}, err
	}
	raw, err := json.Marshal(projection.Diplomacy.OwnWars)
	if err != nil {
		return GovernorWarBoundary{}, err
	}
	var owned visibility.OwnWarProjection
	if err := json.Unmarshal(raw, &owned); err != nil {
		return GovernorWarBoundary{}, err
	}
	if err := ctx.Err(); err != nil {
		return GovernorWarBoundary{}, err
	}
	return GovernorWarBoundary{Identity: input.Identity(), Revision: projection.Revision, Turn: projection.Turn, FirstTurn: decision, Projected: &owned}, nil
}
