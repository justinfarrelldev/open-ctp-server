package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Preserve local controller methods and API while static binding is shared
// with ordinary native gameplay. These wrappers confer no execution authority.
type OriginalGoalPolicy goalpolicy.OriginalGoalPolicy
type OriginalGoalPolicies struct {
	compiled *goalpolicy.OriginalGoalPolicies
}

func (g OriginalGoalPolicy) CompletionPolicy(armyReference bool) retail.GoalCompletionPolicy {
	return goalpolicy.OriginalGoalPolicy(g).CompletionPolicy(armyReference)
}
func (g OriginalGoalPolicy) DiplomacyPolicy(goodOrNeutral bool) retail.GoalDiplomacyPolicy {
	return goalpolicy.OriginalGoalPolicy(g).DiplomacyPolicy(goodOrNeutral)
}
func (g OriginalGoalPolicy) BidPretestPolicy() retail.GoalBidPretestPolicy {
	return goalpolicy.OriginalGoalPolicy(g).BidPretestPolicy()
}
func (g OriginalGoalPolicy) PriorityWeights(priority retail.Utility) retail.PriorityWeights {
	return goalpolicy.OriginalGoalPolicy(g).PriorityWeights(priority)
}
func (p *OriginalGoalPolicies) RulesHash() string {
	if p == nil {
		return ""
	}
	return p.compiled.RulesHash()
}
func (p *OriginalGoalPolicies) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.compiled.CatalogHash()
}
func (p *OriginalGoalPolicies) Goal(id string) (OriginalGoalPolicy, bool) {
	if p == nil {
		return OriginalGoalPolicy{}, false
	}
	goal, known := p.compiled.Goal(id)
	return OriginalGoalPolicy(goal), known
}
func (p *OriginalGoalPolicies) Goals() []OriginalGoalPolicy {
	if p == nil {
		return nil
	}
	goals := p.compiled.Goals()
	out := make([]OriginalGoalPolicy, 0, len(goals))
	for _, goal := range goals {
		out = append(out, OriginalGoalPolicy(goal))
	}
	return out
}
func cloneOriginalOrderPolicy(order rules.RuntimeOrderDefinition) rules.RuntimeOrderDefinition {
	return goalpolicy.CloneOrder(order)
}
func CompileOriginalGoalPolicies(ctx context.Context, program *rules.OriginalAIProgram, public visibility.RulesProjection) (*OriginalGoalPolicies, error) {
	compiled, err := goalpolicy.CompileOriginalGoalPolicies(ctx, program, goalpolicy.OrderPin{ContentHash: public.ContentHash, OrderSchemaVersion: public.OrderSchemaVersion, OrderSourceSHA256: public.OrderSourceSHA256, Orders: public.Orders})
	if err != nil {
		return nil, err
	}
	return &OriginalGoalPolicies{compiled: compiled}, nil
}
