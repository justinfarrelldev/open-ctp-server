package diplomacy

import (
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// OriginalDiplomaticRegardDecays requires explicit source decay blocks from the
// inherited/merged immutable record. A present block's constructor zero is
// known zero; an absent block must not reproduce the uninitialized source pointer.
func OriginalDiplomaticRegardDecays(policy *rules.OriginalAIEffectiveRecord) ([RegardCategoryCount]*RegardDecay, error) {
	var result [RegardCategoryCount]*RegardDecay
	names := [RegardCategoryCount]string{"ScenarioEvent", "MilitaryPowerEvent", "MilitarySafetyEvent", "DiplomacyEvent", "GoldEvent", "KnowledgeEvent", "ProductionEvent"}
	for category, name := range names {
		block, known := policy.Block(name)
		if !known {
			return [RegardCategoryCount]*RegardDecay{}, fmt.Errorf("missing source diplomatic decay block %s", name)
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
			return [RegardCategoryCount]*RegardDecay{}, err
		}
		negative, err := parse("NegativeDecay")
		if err != nil {
			return [RegardCategoryCount]*RegardDecay{}, err
		}
		result[category] = &RegardDecay{Positive: positive, Negative: negative}
	}
	return result, nil
}
