package retail

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
)

type RegardCategory = diplomacy.RegardCategory
type RegardDecay = diplomacy.RegardDecay
type DiplomaticRegardEvent = diplomacy.DiplomaticRegardEvent
type DiplomaticRegardState = diplomacy.DiplomaticRegardState
type DiplomaticRegardRecompute = diplomacy.DiplomaticRegardRecompute
type DiplomaticTreaties = diplomacy.DiplomaticTreaties

const RegardScenario = diplomacy.RegardScenario
const RegardMilitaryPower = diplomacy.RegardMilitaryPower
const RegardMilitarySafety = diplomacy.RegardMilitarySafety
const RegardDiplomacy = diplomacy.RegardDiplomacy
const RegardGold = diplomacy.RegardGold
const RegardKnowledge = diplomacy.RegardKnowledge
const RegardProduction = diplomacy.RegardProduction
const RegardCategoryCount = diplomacy.RegardCategoryCount
const MaxDiplomaticRegardEvents = diplomacy.MaxDiplomaticRegardEvents

func BaseDiplomaticRegard(t DiplomaticTreaties) int64 { return diplomacy.BaseDiplomaticRegard(t) }
func ApplyDiplomaticTrustChange(current, delta int64) (int64, error) {
	return diplomacy.ApplyDiplomaticTrustChange(current, delta)
}
func NewDiplomaticRegardEvent(round, delta, duration int64, explanation string) (DiplomaticRegardEvent, error) {
	return diplomacy.NewDiplomaticRegardEvent(round, delta, duration, explanation)
}
func RecomputeDiplomaticRegard(ctx context.Context, state DiplomaticRegardState, facts DiplomaticRegardRecompute) (DiplomaticRegardState, error) {
	return diplomacy.RecomputeDiplomaticRegard(ctx, state, facts)
}
