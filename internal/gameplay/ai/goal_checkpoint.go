package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const goalMemoryWorkKey = "goal_roster"

func goalMemoryFromRoot(ctx context.Context, input ControllerInput, policies *OriginalGoalPolicies, root map[string]json.RawMessage) (*GoalMemory, error) {
	raw, present := root[goalMemoryWorkKey]
	if !present {
		return nil, nil
	}
	var envelope controllerComponentEnvelope
	if err := decodeStrictControllerJSON(raw, &envelope); err != nil {
		return nil, err
	}
	memory, err := DecodeGoalMemory(ctx, envelope.Data, envelope.SHA256, input.Identity(), policies)
	if err != nil {
		return nil, err
	}
	if err := validateControllerComponentTurn(input, memory.LastTurn); err != nil {
		return nil, err
	}
	if err := validateGoalMemoryInput(ctx, input, memory, policies); err != nil {
		return nil, err
	}
	return &memory, nil
}

// GoalMemoryFromWork reads only this actor's admitted opaque component. It does
// not access a second store or pretend to validate all other controller phases.
func GoalMemoryFromWork(ctx context.Context, input ControllerInput, policies *OriginalGoalPolicies) (*GoalMemory, error) {
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return goalMemoryFromRoot(ctx, input, policies, root)
}
func validateGoalCheckpointProgress(ctx context.Context, previous, current GoalMemory) error {
	if current.LastSequence < previous.LastSequence || current.LastRevision < previous.LastRevision || current.LastTurn < previous.LastTurn {
		return fmt.Errorf("persistent goal creation/frontier cannot rewind")
	}
	old := make(map[string]GoalInstance, len(previous.Live)+len(previous.Pending))
	live := make(map[string]bool, len(previous.Live))
	for _, goal := range previous.Live {
		old[goal.ID] = goal
		live[goal.ID] = true
	}
	for _, goal := range previous.Pending {
		old[goal.ID] = goal
	}
	for collection, goals := range [][]GoalInstance{current.Live, current.Pending} {
		for _, goal := range goals {
			if err := ctx.Err(); err != nil {
				return err
			}
			before, existed := old[goal.ID]
			if existed {
				if before != goal || collection == 1 && live[goal.ID] {
					return fmt.Errorf("persistent map goal identity/target rebound or live goal requeued")
				}
			} else if goal.Sequence <= previous.LastSequence {
				return fmt.Errorf("discarded/removed source goal ID cannot be resurrected")
			}
		}
	}
	return nil
}

// PrepareGoalMemoryCheckpoint preserves other component fields/number lexemes
// and returns the ordinary expected-sequence/hash work transition. Nothing is
// committed unless the caller's next ordinary authoritative command succeeds.
func PrepareGoalMemoryCheckpoint(ctx context.Context, input ControllerInput, memory GoalMemory, policies *OriginalGoalPolicies) (*engine.AIWorkTransition, error) {
	if err := validateGoalMemoryInput(ctx, input, memory, policies); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	previous, err := goalMemoryFromRoot(ctx, input, policies, root)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		if err := validateGoalCheckpointProgress(ctx, *previous, memory); err != nil {
			return nil, err
		}
	}
	raw, hash, err := EncodeGoalMemory(memory, policies)
	if err != nil {
		return nil, err
	}
	return prepareControllerComponentWork(input, root, goalMemoryWorkKey, raw, hash)
}
