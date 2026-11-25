package diplomacy

import (
	"fmt"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// OriginalDiplomaticMotivationPriorities reads the admitted CURRENT country
// strategy. It does not select/reinitialize policy or supply missing getters.
func OriginalDiplomaticMotivationPriorities(strategy *rules.OriginalAIEffectiveRecord) (DiplomaticMotivationPriorities, error) {
	var result DiplomaticMotivationPriorities
	if strategy == nil {
		return result, fmt.Errorf("diplomatic motivations require actual country strategy")
	}
	for _, field := range []struct {
		key    string
		target **int64
	}{
		{"FearCityDefense", &result.FearCityDefense},
		{"FearPiracy", &result.FearPiracy},
		{"FearScienceRank", &result.FearScienceRank},
		{"FearMilitaryRank", &result.FearMilitaryRank},
		{"FearTradeRank", &result.FearTradeRank},
		{"FearPollution", &result.FearPollution},
		{"DesireAttack", &result.DesireAttack},
		{"DesireGold", &result.DesireGold},
		{"DesireMakeFriend", &result.DesireMakeFriend},
		{"DesireEnlistFriend", &result.DesireEnlistFriend},
	} {
		raw, known := strategy.Scalar(field.key)
		if !known {
			continue
		}
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return DiplomaticMotivationPriorities{}, fmt.Errorf("invalid source motivation priority %s: %w", field.key, err)
		}
		*field.target = &value
	}
	return result, nil
}
