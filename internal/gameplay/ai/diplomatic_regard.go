package ai

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func OriginalDiplomaticRegardDecays(policy *rules.OriginalAIEffectiveRecord) ([retail.RegardCategoryCount]*retail.RegardDecay, error) {
	return diplomacy.OriginalDiplomaticRegardDecays(policy)
}
