package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
)

// The source compares five turn-strength categories (Player.cpp9226). Foreign
// private turn statistics are deliberately not a controller input (AI-001).
// Instead, classify an explicitly ESTIMATED observed-force lower bound only if
// all nonnegative completions give the same category. No endpoint is saved as
// exact foreign strength and no missing history is repaired by this reader.
func nativeDiplomaticObservedRelativeStrength(ctx context.Context, state State, actor string, analysis *NativeParticipantMapAnalysis) (map[string]diplomacy.DiplomaticStrengthKnowledge, error) {
	out := map[string]diplomacy.DiplomaticStrengthKnowledge{}
	if ctx == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if analysis == nil {
		return out, nil
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil {
		return nil, err
	}
	if cursor == nil || cursor.Strengths == nil || len(cursor.Strengths.Records) == 0 {
		return out, nil
	}
	record := cursor.Strengths.Records[len(cursor.Strengths.Records)-1]
	before, now := record.Callback, analysis.Callback
	if before.Actor != actor || now.Actor != actor || before.PlayerRound != now.PlayerRound || before.ParticipantInvocation != now.ParticipantInvocation || before.EventSerial != now.EventSerial || before.FrameGeneration >= now.FrameGeneration {
		return out, nil
	}
	values := []int64{}
	for _, category := range []int{10, 4, 11, 12, 13} {
		section := record.Sections[category]
		if section.Value == nil || *section.Value < 0 {
			return out, nil
		}
		values = append(values, int64(*section.Value))
	}
	own := diplomacy.DiplomaticStrengthFacts{Units: values[0], Gold: values[1], Buildings: values[2], Wonders: values[3], Production: values[4]}
	for _, peer := range analysis.PeerTotals {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if peer.PlayerID == actor || peer.UnitCostLowerBound == nil {
			continue
		}
		relative, err := diplomacy.ObserveDiplomaticStrengthLowerBound(&own, &diplomacy.DiplomaticStrengthFacts{Units: *peer.UnitCostLowerBound})
		if err != nil {
			return nil, err
		}
		out[peer.PlayerID] = relative
	}
	return out, nil
}
