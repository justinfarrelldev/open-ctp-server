package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSettlementDecisionVersion = "ctp2-observer-settlement-decision-v1"

// Observer planning utility, NOT source RawPriority or an interval endpoint.
// Retains all authorized map/settlement/strategy contributions, but omits each
// explicitly unavailable foreign-center/choke term rather than inventing it.
// Source bounds, UNKNOWN markers, and exact needed force remain unchanged.
type NativeSourceSettlementDecision struct {
	Version           string `json:"version"`
	Estimated         bool   `json:"estimated"`
	OmitForeignCenter bool   `json:"omit_foreign_center"`
	OmitChokePoint    bool   `json:"omit_choke_point"`
	Priority          int64  `json:"priority"`
}

func (p *NativeSourceSettlementDecision) UnmarshalJSON(raw []byte) error {
	var next NativeSourceSettlementDecision
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &next.Version, "estimated": &next.Estimated, "omit_foreign_center": &next.OmitForeignCenter, "omit_choke_point": &next.OmitChokePoint, "priority": &next.Priority}); err != nil {
		return err
	}
	*p = next
	return nil
}
func nativeSourceSettlementDecision(in *NativeSourceSettlementEvaluation, definition goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (*NativeSourceSettlementDecision, error) {
	return (*nativeExploreStaticPreparation)(nil).settlementDecision(in, definition, program)
}

func (prep *nativeExploreStaticPreparation) settlementDecision(in *NativeSourceSettlementEvaluation, definition goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (*NativeSourceSettlementDecision, error) {
	if in == nil || (in.ForeignSquaredBound == nil && !in.ChokePointUnknown) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	// Validate the complete retained input before consuming any contribution.
	if _, _, err := prep.settlementRange(context.Background(), *in, definition, program); err != nil {
		return nil, err
	}
	strategy, err := prep.strategy(program, in.Strategy)
	if err != nil {
		return nil, err
	}
	goals, err := prep.strategyGoals(strategy)
	if err != nil {
		return nil, err
	}
	for _, g := range goals {
		if g.GoalID == definition.ID {
			weights := definition.PriorityWeights(retail.Utility(g.Priority))
			if in.ForeignSquaredBound != nil {
				weights.DistanceEnemy = 0
			}
			if in.ChokePointUnknown {
				weights.ChokePoint = 0
			}
			priority, err := retail.RawPriority(weights, retail.PriorityFacts(in.Facts))
			if err != nil {
				return nil, err
			}
			return &NativeSourceSettlementDecision{Version: nativeSettlementDecisionVersion, Estimated: true, OmitForeignCenter: in.ForeignSquaredBound != nil, OmitChokePoint: in.ChokePointUnknown, Priority: int64(priority)}, nil
		}
	}
	return nil, ErrNativeSourceFrameUnavailable
}
func (prep *nativeExploreStaticPreparation) validateSettlementDecision(rulesHash string, goal NativeSourceGoal, r *rules.RuntimeRules) error {
	e := goal.Evaluation
	if e == nil || e.SettlementDecision == nil {
		return nil
	}
	if e.Settlement == nil || e.PriorityBounds == nil || e.RawPriority != nil || e.Explore != nil || e.City != nil {
		return ErrNativeSourceFrameUnavailable
	}
	program, err := prep.exploreProgram(r)
	if err != nil {
		return err
	}
	policies, err := prep.policies(rulesHash, r, program)
	if err != nil {
		return err
	}
	definition, known := policies.Goal(goal.TypeID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	want, err := prep.settlementDecision(e.Settlement, definition, program)
	if err != nil {
		return err
	}
	if *want != *e.SettlementDecision {
		return fmt.Errorf("observer settlement decision differs from disclosed contributions")
	}
	return nil
}
