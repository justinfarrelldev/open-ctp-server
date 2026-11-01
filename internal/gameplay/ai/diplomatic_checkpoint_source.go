package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
)

func validatePersistentSourceBindings(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, r persistentDiplomaticCheckpoint) error {
	identityHash, err := actualDiplomaticIdentityHash(in, r.State.PersonalityID)
	if err != nil {
		return err
	}
	if identityHash != r.State.NativeIdentityHash {
		return fmt.Errorf("saved diplomacy lacks actual constructor identity binding")
	}
	return validateDiplomaticStrategySourceBindings(ctx, in, p, r)
}
func validateDiplomaticStrategySourceBindings(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, r persistentDiplomaticCheckpoint) error {
	initial, _, err := InitializeOriginalStrategicPolicy(ctx, p, r.State.PersonalityID)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(initial, r.State.InitialStrategy) {
		return fmt.Errorf("initial diplomatic strategy is not actual native constructor")
	}
	for _, state := range []*PersistentDiplomaticState{r.Base, &r.State} {
		if state == nil {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		_, strategy, err := p.AdvanceRetainedStrategy(state.Strategy.Composition, nil)
		if err != nil {
			return err
		}
		if state.LastFinishedTurn == 0 {
			if !reflect.DeepEqual(state.MotivationPolicy, DiplomaticMotivationPolicySnapshot{}) || len(state.Motivations) != 0 {
				return fmt.Errorf("motivations predate actual native source phase")
			}
		} else {
			expected, err := compileDiplomaticMotivationPolicy(strategy)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(expected, state.MotivationPolicy) {
				return fmt.Errorf("saved native strategy motivation policy changed")
			}
		}
	}
	for _, step := range r.Transitions {
		if step.Finish == nil {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		_, strategy, err := p.AdvanceRetainedStrategy(step.Finish.Retained.Composition, nil)
		if err != nil {
			return err
		}
		expected, err := compileDiplomaticMotivationPolicy(strategy)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(expected, step.Finish.Policy) {
			return fmt.Errorf("native phase motivation coefficients differ from pinned source")
		}
	}
	return nil
}
