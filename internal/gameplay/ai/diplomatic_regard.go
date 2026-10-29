package ai

import (
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// OriginalDiplomaticRegardDecays requires explicit source decay blocks from the
// inherited/merged immutable record. A present block's constructor zero is
// known zero; an absent block must not reproduce the uninitialized source pointer.
func OriginalDiplomaticRegardDecays(policy *rules.OriginalAIEffectiveRecord) ([retail.RegardCategoryCount]*retail.RegardDecay, error) {
	var result [retail.RegardCategoryCount]*retail.RegardDecay
	names := [retail.RegardCategoryCount]string{"ScenarioEvent", "MilitaryPowerEvent", "MilitarySafetyEvent", "DiplomacyEvent", "GoldEvent", "KnowledgeEvent", "ProductionEvent"}
	for category, name := range names {
		block, known := policy.Block(name)
		if !known {
			return [retail.RegardCategoryCount]*retail.RegardDecay{}, fmt.Errorf("missing source diplomatic decay block %s", name)
		}
		parse := func(key string) (float64, error) {
			value, err := strconv.ParseFloat(block.FirstValue(key), 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1 {
				return 0, fmt.Errorf("invalid source diplomatic decay %s.%s", name, key)
			}
			return value, nil
		}
		positive, err := parse("PositiveDecay")
		if err != nil {
			return [retail.RegardCategoryCount]*retail.RegardDecay{}, err
		}
		negative, err := parse("NegativeDecay")
		if err != nil {
			return [retail.RegardCategoryCount]*retail.RegardDecay{}, err
		}
		result[category] = &retail.RegardDecay{Positive: positive, Negative: negative}
	}
	return result, nil
}
