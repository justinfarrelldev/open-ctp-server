package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
)

type DiplomaticRegardBucket = diplomacy.DiplomaticRegardBucket
type DiplomaticRegardSummary = diplomacy.DiplomaticRegardSummary

const maxDiplomaticRegardBuckets = diplomacy.MaxDiplomaticRegardBuckets

func addSummarizedRegard(s DiplomaticRegardSummary, category retail.RegardCategory, event retail.DiplomaticRegardEvent) (DiplomaticRegardSummary, error) {
	return diplomacy.AddSummarizedRegard(s, category, event)
}
func recomputeSummarizedRegard(ctx context.Context, s DiplomaticRegardSummary, f retail.DiplomaticRegardRecompute) (DiplomaticRegardSummary, retail.DiplomaticRegardState, error) {
	return diplomacy.RecomputeSummarizedRegard(ctx, s, f)
}
