package ai

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func cloneGoalMemory(memory GoalMemory) GoalMemory {
	memory.Live = append([]GoalInstance(nil), memory.Live...)
	memory.Pending = append([]GoalInstance(nil), memory.Pending...)
	return memory
}

// NewGoalMemory establishes an explicit source-boundary baseline. It does not
// reconstruct pre-activation target/event history or migrate a legacy policy.
func NewGoalMemory(ctx context.Context, input ControllerInput, policies *OriginalGoalPolicies) (GoalMemory, error) {
	if input.Projection.World == nil {
		return GoalMemory{}, fmt.Errorf("goal memory requires public world geometry")
	}
	world := input.Projection.World
	memory := GoalMemory{Schema: GoalMemoryVersion, Identity: input.Identity(), Grid: retail.AnalysisGridConfig{Width: world.Width, Height: world.Height, Resolution: 1, WrapX: world.WrapX, WrapY: world.WrapY}, OriginX: world.MinX, OriginY: world.MinY, LastRevision: input.Projection.Revision, LastTurn: input.Projection.Turn}
	if err := validateGoalMemoryInput(ctx, input, memory, policies); err != nil {
		return GoalMemory{}, err
	}
	return memory, nil
}

// QueueMapGoals assigns portable source creation IDs to NEW callback goals.
// Native live counts remain unchanged until MergePendingGoals. A failed pure
// transition cannot consume IDs or mutate its caller's admitted prior memory.
func QueueMapGoals(ctx context.Context, input ControllerInput, memory GoalMemory, policies *OriginalGoalPolicies, targets []retail.MapGoalTarget) (GoalMemory, error) {
	if err := validateGoalMemoryInput(ctx, input, memory, policies); err != nil {
		return GoalMemory{}, err
	}
	if len(targets) > MaxPersistentGoals-len(memory.Live)-len(memory.Pending) {
		return GoalMemory{}, fmt.Errorf("pending source goal queue exceeds bound")
	}
	result := cloneGoalMemory(memory)
	for _, seed := range targets {
		if err := ctx.Err(); err != nil {
			return GoalMemory{}, err
		}
		definition, known := goalMemoryPolicy(policies, seed.GoalID)
		if !known {
			return GoalMemory{}, fmt.Errorf("source map goal definition is unpinned")
		}
		target := GoalTargetReference{Kind: seed.Kind, PositionKnown: true, X: seed.X, Y: seed.Y, BasedOnMemory: seed.BasedOnMemory}
		if err := validateGoalTarget(target, definition, result.Grid); err != nil {
			return GoalMemory{}, err
		}
		if result.LastSequence == math.MaxUint64 {
			return GoalMemory{}, fmt.Errorf("source goal creation sequence exhausted")
		}
		result.LastSequence++
		result.Pending = append(result.Pending, GoalInstance{ID: goalInstanceID(result.LastSequence), DefinitionID: definition.ID, TypeOrder: definition.Ordinal, Sequence: result.LastSequence, Target: target})
	}
	result.LastRevision = input.Projection.Revision
	result.LastTurn = input.Projection.Turn
	if err := validateGoalMemory(ctx, result, memory.Identity, policies); err != nil {
		return GoalMemory{}, err
	}
	return result, nil
}

type settlementGoalIdentity struct {
	definition, army, city, unit string
	x, y                         int
	known                        bool
}

func sourceSettlementGoalIdentity(goal GoalInstance) settlementGoalIdentity {
	return settlementGoalIdentity{definition: strings.ToLower(goal.DefinitionID), army: goal.Target.ArmyID, city: goal.Target.CityID, unit: goal.Target.UnitID, x: goal.Target.X, y: goal.Target.Y, known: goal.Target.PositionKnown}
}

// MergePendingGoals ports the initial Prioritize_Goals queue merge. Only goal
// definitions enabled for settlement deduplicate native equality targets. Seed
// origin/memory labels are NOT part of the CTPGoal equality predicate. IDs of
// discarded new objects remain consumed; no pointer/compiler tie is reproduced.
// Current invalidity/completion/removal/prioritization is a separate source phase.
func MergePendingGoals(ctx context.Context, input ControllerInput, memory GoalMemory, policies *OriginalGoalPolicies) (GoalMemory, error) {
	if err := validateGoalMemoryInput(ctx, input, memory, policies); err != nil {
		return GoalMemory{}, err
	}
	result := cloneGoalMemory(memory)
	seen := make(map[settlementGoalIdentity]bool)
	for _, goal := range result.Live {
		if err := ctx.Err(); err != nil {
			return GoalMemory{}, err
		}
		definition, _ := goalMemoryPolicy(policies, goal.DefinitionID)
		if definition.Targets&(retail.GoalTargetSettleLand|retail.GoalTargetSettleSea) != 0 {
			seen[sourceSettlementGoalIdentity(goal)] = true
		}
	}
	for _, goal := range result.Pending {
		if err := ctx.Err(); err != nil {
			return GoalMemory{}, err
		}
		definition, _ := goalMemoryPolicy(policies, goal.DefinitionID)
		if definition.Targets&(retail.GoalTargetSettleLand|retail.GoalTargetSettleSea) != 0 {
			key := sourceSettlementGoalIdentity(goal)
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		result.Live = append(result.Live, goal)
	}
	// Separate native per-type lists; retain old within-type match/priority list
	// order and append new same-type objects at the tail, not by mutable pointers.
	sort.SliceStable(result.Live, func(i, j int) bool { return result.Live[i].TypeOrder < result.Live[j].TypeOrder })
	result.Pending = nil
	result.LastRevision = input.Projection.Revision
	result.LastTurn = input.Projection.Turn
	if err := validateGoalMemory(ctx, result, memory.Identity, policies); err != nil {
		return GoalMemory{}, err
	}
	return result, nil
}
