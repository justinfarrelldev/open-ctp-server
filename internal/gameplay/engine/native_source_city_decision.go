package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeCityDecisionVersion = "ctp2-observer-city-decision-v1"
const nativeSourceCityChokeUnavailable = "unobserved-city-choke"

// Observer planning utility, not source RawPriority or an exact interval
// endpoint. Omit only the disclosed unavailable choke contribution. The source
// weights, UNKNOWN marker, both truth-completion bounds and needed force remain
// unchanged. This data does not create a task or authorize any ordinary body.
type NativeSourceCityDecision struct {
	Version        string `json:"version"`
	Estimated      bool   `json:"estimated"`
	OmitChokePoint bool   `json:"omit_choke_point"`
	Priority       int64  `json:"priority"`
}

func (p *NativeSourceCityDecision) UnmarshalJSON(raw []byte) error {
	var next NativeSourceCityDecision
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &next.Version, "estimated": &next.Estimated, "omit_choke_point": &next.OmitChokePoint, "priority": &next.Priority}); err != nil {
		return err
	}
	*p = next
	return nil
}

func nativeSourceCityDecision(in *NativeSourceCityEvaluation, d goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (*NativeSourceCityDecision, error) {
	if in == nil || !in.ChokePointUnknown {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if _, _, err := nativeSourceCityEvaluationRange(context.Background(), *in, d, program); err != nil {
		return nil, err
	}
	return (*nativeExploreStaticPreparation)(nil).cityDecisionAfterRange(in, d, program)
}

// Only used immediately after the range check on the same retained facts.
func (prep *nativeExploreStaticPreparation) cityDecisionAfterRange(in *NativeSourceCityEvaluation, d goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (*NativeSourceCityDecision, error) {
	strategy, err := prep.strategy(program, in.Strategy)
	if err != nil {
		return nil, err
	}
	goals, err := prep.strategyGoals(strategy)
	if err != nil {
		return nil, err
	}
	for _, g := range goals {
		if g.GoalID != d.ID {
			continue
		}
		weights := d.PriorityWeights(retail.Utility(g.Priority))
		weights.ChokePoint = 0 // disclosed policy omission, NOT a false source fact
		priority, err := retail.RawPriority(weights, retail.PriorityFacts(in.Facts))
		if err != nil {
			return nil, err
		}
		return &NativeSourceCityDecision{Version: nativeCityDecisionVersion, Estimated: true, OmitChokePoint: true, Priority: int64(priority)}, nil
	}
	return nil, ErrNativeSourceFrameUnavailable
}

func (prep *nativeExploreStaticPreparation) validateCityDecision(e *NativeSourceGoalEvaluation, d goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) error {
	if e == nil || e.City == nil || !e.City.ChokePointUnknown || e.CityDecision == nil || e.RawPriority != nil || e.PriorityBounds == nil || e.Needed == nil || e.Explore != nil || e.Settlement != nil || e.SettlementDecision != nil || e.Unavailable != nativeSourceCityChokeUnavailable {
		return ErrNativeSourceFrameUnavailable
	}
	bounds, needed, err := prep.cityRange(context.Background(), *e.City, d, program)
	if err != nil {
		return err
	}
	if bounds != *e.PriorityBounds || needed != *e.Needed {
		return fmt.Errorf("source city range/needed force differs from retained inputs")
	}
	want, err := prep.cityDecisionAfterRange(e.City, d, program)
	if err != nil {
		return err
	}
	if *want != *e.CityDecision {
		return fmt.Errorf("observer city decision differs from disclosed contributions")
	}
	return nil
}
