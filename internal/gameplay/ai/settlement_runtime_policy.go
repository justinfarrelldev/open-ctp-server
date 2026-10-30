package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

const SettlementRuntimeVersion = "ctp2-observed-land-settlement-scheduler-v1"

type SettlementRuntimePolicy struct {
	goals       *OriginalGoalPolicies
	strategy    *rules.OriginalAIEffectiveRecord
	active      []rules.OriginalAIGoalElement
	settlement  retail.SettlementPolicy
	distance    retail.Utility
	forces      map[string]retail.GoalStrengthPolicy
	unsupported []string
	hash        string
}

func CompileSettlementRuntimePolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord, public visibility.RulesProjection) (*SettlementRuntimePolicy, error) {
	if ctx == nil || program == nil || strategy == nil {
		return nil, fmt.Errorf("settlement runtime requires pinned source policy")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strategy.CatalogHash() != program.ContentHash() {
		return nil, fmt.Errorf("foreign active settlement strategy")
	}
	goals, err := CompileOriginalGoalPolicies(ctx, program, public)
	if err != nil {
		return nil, err
	}
	scalar := func(name string) (int64, error) {
		raw, known := strategy.Scalar(name)
		value, err := strconv.ParseInt(raw, 10, 32)
		if !known || err != nil {
			return 0, fmt.Errorf("missing native settlement %s", name)
		}
		return value, nil
	}
	score, err := scalar("MinSettleScore")
	if err != nil {
		return nil, err
	}
	distance, err := scalar("MinSettleDistance")
	if err != nil {
		return nil, err
	}
	modifier, err := scalar("DistanceModifierFactor")
	if err != nil {
		return nil, err
	}
	active, err := strategy.Goals()
	if err != nil {
		return nil, err
	}
	policy := &SettlementRuntimePolicy{forces: make(map[string]retail.GoalStrengthPolicy), goals: goals, strategy: strategy, settlement: retail.SettlementPolicy{MinimumScore: score, MinimumDistance: distance}, distance: retail.Utility(modifier)}
	for _, element := range active {
		goal, known := goals.Goal(element.GoalID)
		if !known {
			return nil, fmt.Errorf("active source settlement reference unavailable")
		}
		if goal.Targets != retail.GoalTargetSettleLand {
			policy.unsupported = append(policy.unsupported, goal.ID)
			continue
		}
		if goal.Order.EventName != "SettleOrder" || goal.Order.Gold != 0 || goal.Order.Move != 100 {
			return nil, fmt.Errorf("unsupported native settle-to-ordinary body mapping")
		}
		force, err := goal.StrengthPolicy(strategy)
		if err != nil {
			return nil, err
		}
		policy.forces[goal.ID] = force
		policy.active = append(policy.active, element)
	}
	if len(policy.active) == 0 {
		return nil, fmt.Errorf("no active supported native land settlement goal")
	}
	raw, err := json.Marshal(struct {
		Catalog, Rules string
		Active         []rules.OriginalAIGoalElement
		Settlement     retail.SettlementPolicy
		Distance       retail.Utility
		Goals          []OriginalGoalPolicy
		Forces         map[string]retail.GoalStrengthPolicy
		AllActive      []rules.OriginalAIGoalElement
	}{program.ContentHash(), public.ContentHash, policy.active, policy.settlement, policy.distance, goals.Goals(), policy.forces, active})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	policy.hash = hex.EncodeToString(sum[:])
	return policy, nil
}

func (p *SettlementRuntimePolicy) UnsupportedGoals() []string {
	if p == nil {
		return nil
	}
	return append([]string(nil), p.unsupported...)
}
