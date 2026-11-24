package retail

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
)

const DiplomaticMinRegard int64 = diplomacy.DiplomaticMinRegard
const DiplomaticHotwarRegard int64 = diplomacy.DiplomaticHotwarRegard
const DiplomaticColdwarRegard int64 = diplomacy.DiplomaticColdwarRegard
const DiplomaticNeutralRegard int64 = diplomacy.DiplomaticNeutralRegard
const DiplomaticFriendRegard int64 = diplomacy.DiplomaticFriendRegard
const DiplomaticAlliedRegard int64 = diplomacy.DiplomaticAlliedRegard
const DiplomaticMaxRegard int64 = diplomacy.DiplomaticMaxRegard

type DiplomaticPersonality = diplomacy.DiplomaticPersonality
type DiplomaticWarFacts = diplomacy.DiplomaticWarFacts

func validateDiplomaticContext(ctx context.Context) error {
	if ctx == nil {
		return diplomacy.ValidateContext(ctx)
	}
	return ctx.Err()
}
func validateDiplomaticRelative(r DiplomaticStrengthKnowledge) error {
	return diplomacy.ValidateDiplomaticRelative(r)
}
func validateDiplomaticRegard(v ...*int64) error { return diplomacy.ValidateDiplomaticRegard(v...) }
func ComputeDiplomaticWarDesire(ctx context.Context, p DiplomaticPersonality, f DiplomaticWarFacts) (DiplomaticDecision, error) {
	return diplomacy.ComputeDiplomaticWarDesire(ctx, p, f)
}
