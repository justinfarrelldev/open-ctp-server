package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSliderExpectations(in ControllerInput) (retail.SliderExpectations, bool) {
	p := in.Projection
	if p.Rules == nil || p.Diplomacy == nil {
		return retail.SliderExpectations{}, false
	}
	for _, g := range p.Rules.Governments {
		if g.ID == p.Diplomacy.GovernmentID {
			return retail.SliderExpectations{Production: int64(g.WorkdayExpectation), Gold: int64(g.WagesExpectation), Food: int64(g.RationsExpectation)}, true
		}
	}
	return retail.SliderExpectations{}, false
}

func nativeSliderCandidate(in ControllerInput, social engine.EconomicSocialSettings) (*Candidate, error) {
	for _, a := range in.Projection.LegalActions {
		if a.Command != engine.CommandSetSocialPolicy || a.EntityID != in.Projection.ViewerPlayerID {
			continue
		}
		// A three-field ordinary form advertises bounded parameter choices, not
		// authority for its heuristic sample payload to select source strategy.
		fields := map[string]bool{}
		for _, f := range a.Fields {
			fields[f] = true
		}
		if !fields["workday"] || !fields["wages"] || !fields["rations"] {
			continue
		}
		data, err := json.Marshal(map[string]int{"workday": social.Workday, "wages": social.Wages, "rations": social.Rations})
		if err != nil {
			return nil, err
		}
		return &Candidate{Type: engine.CommandSetSocialPolicy, Payload: data}, nil
	}
	return nil, ErrEconomicForecastUnavailable
}

func planNativeSourceSliders(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram, reset bool) (bool, *Candidate, error) {
	expect, known := nativeSliderExpectations(in)
	if !known {
		return false, nil, nil
	}
	p := in.Projection.Diplomacy
	if p.Workday == nil || p.Wages == nil || p.Rations == nil {
		return false, nil, nil
	}
	if !reset && in.nativeSliderSelection != nil {
		return finishNativeSliderChoice(in, *in.nativeSliderSelection)
	}
	setting := retail.SliderSetting{}
	if !reset {
		if in.NativeEconomicSource == nil {
			return false, nil, nil
		}
		_, strategy, err := program.AdvanceRetainedStrategy(in.Projection.OwnNativeParticipant.CurrentStrategy, nil)
		if err != nil {
			return false, nil, err
		}
		policy, preferences, err := engine.CompileNativeSliderPolicy(program, strategy)
		if err != nil {
			return false, nil, err
		}
		evaluator := func(c context.Context, s retail.SliderSetting) (retail.SliderTests, error) {
			result, err := AssessOwnedNativeSliderEconomy(c, in, in.NativeEconomicSource, s, expect, policy)
			if err != nil {
				return retail.SliderTests{}, err
			}
			if !result.Known {
				return retail.SliderTests{}, ErrEconomicForecastUnavailable
			}
			return result.Tests, nil
		}
		setting, err = retail.OptimizeSliderSettings(ctx, setting, expect, preferences, evaluator)
		if err != nil {
			if err == ErrEconomicForecastUnavailable {
				return false, nil, nil
			}
			return false, nil, err
		}
	}
	social := engine.EconomicSocialSettings{Workday: int(expect.Production - setting.Production), Wages: int(expect.Gold - setting.Gold), Rations: int(expect.Food - setting.Food)}
	return finishNativeSliderChoice(in, social)
}

func finishNativeSliderChoice(in ControllerInput, social engine.EconomicSocialSettings) (bool, *Candidate, error) {
	p := in.Projection.Diplomacy
	for _, value := range []int{social.Workday, social.Wages, social.Rations} {
		if value < -2 || value > 2 {
			return false, nil, fmt.Errorf("source slider result outside native range")
		}
	}
	empty := true
	for _, city := range in.Projection.Cities {
		if city.OwnerID == in.Projection.ViewerPlayerID {
			empty = false
			break
		}
	}
	if empty && social.Workday == *p.Workday && social.Wages == *p.Wages && social.Rations == *p.Rations {
		return true, nil, nil
	}
	candidate, err := nativeSliderCandidate(in, social)
	return err == nil, candidate, err
}
