package ai

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The controller and native scheduler use the same source force block binding,
// including optional-presence, exact mode and checked garrison requirements.
func ComposeOriginalGarrisonPolicy(strategy *rules.OriginalAIEffectiveRecord) (retail.CityGarrisonPolicy, error) {
	return goalpolicy.ComposeOriginalGarrisonPolicy(strategy)
}
func (g OriginalGoalPolicy) StrengthPolicy(strategy *rules.OriginalAIEffectiveRecord) (retail.GoalStrengthPolicy, error) {
	return goalpolicy.OriginalGoalPolicy(g).StrengthPolicy(strategy)
}
