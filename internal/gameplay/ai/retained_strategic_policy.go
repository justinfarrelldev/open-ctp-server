package ai

import (
	"context"
	"errors"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ErrOriginalStrategicObservationIncomplete denotes normal missing observer
// knowledge, not malformed data. Pure retained advancement still refuses it;
// a running planner can yield without discarding already justified body progress.
var ErrOriginalStrategicObservationIncomplete = errors.New("retained next strategy needs complete observer predicates")

// Static retained composition, NOT actor/turn-bound durable AI work or permission
// to select a phase. Controller admission/CAS must bind that separate boundary.
type RetainedOriginalStrategicPolicy struct {
	PersonalityID string                           `json:"personality_id"`
	Composition   rules.OriginalAIRetainedStrategy `json:"composition"`
}

func InitializeOriginalStrategicPolicy(ctx context.Context, program *rules.OriginalAIProgram, personalityID string) (RetainedOriginalStrategicPolicy, OriginalStrategicPolicy, error) {
	var memory RetainedOriginalStrategicPolicy
	var zero OriginalStrategicPolicy
	if ctx == nil {
		return memory, zero, fmt.Errorf("strategy constructor needs context")
	}
	if err := ctx.Err(); err != nil {
		return memory, zero, err
	}
	indexed, known := program.Record("Personality", personalityID)
	if !known {
		return memory, zero, fmt.Errorf("strategy constructor personality unavailable")
	}
	base := retail.InitialStrategicBase(originalStrategicPersonality(indexed))
	composition, err := program.NewRetainedStrategy(base)
	if err != nil {
		return memory, zero, err
	}
	strategy, err := program.Strategy(base, nil)
	if err != nil {
		return memory, zero, err
	}
	if err := ctx.Err(); err != nil {
		return memory, zero, err
	}
	memory = RetainedOriginalStrategicPolicy{PersonalityID: indexed.Record.ID, Composition: composition}
	policy := OriginalStrategicPolicy{CatalogHash: program.ContentHash(), PersonalityID: indexed.Record.ID, PersonalityOrdinal: indexed.Ordinal, Selection: retail.StrategicSelection{Base: base, States: []retail.StrategicState{}}, Strategy: strategy}
	return memory, policy, nil
}

// The explicit Init is never reconstructed from current snapshot callbacks.
// Next considers current known candidates, then MERGES into previous composition
// while preserving constructor masks and prior unmentioned values. Incomplete
// predicates do not authorize committing an apparently complete next policy.
func AdvanceOriginalStrategicPolicy(ctx context.Context, program *rules.OriginalAIProgram, previous RetainedOriginalStrategicPolicy, facts retail.StrategicObservation) (RetainedOriginalStrategicPolicy, OriginalStrategicPolicy, error) {
	var zero RetainedOriginalStrategicPolicy
	var empty OriginalStrategicPolicy
	expected, initial, err := InitializeOriginalStrategicPolicy(ctx, program, previous.PersonalityID)
	if err != nil {
		return zero, empty, err
	}
	if previous.PersonalityID != expected.PersonalityID || previous.Composition.Base != expected.Composition.Base {
		return zero, empty, fmt.Errorf("retained source personality/base binding changed")
	}
	if initial.PersonalityOrdinal == 0 {
		if len(previous.Composition.Overlays) != 0 {
			return zero, empty, fmt.Errorf("source barbarian strategy cannot have prior overlays")
		}
		if _, _, err := program.AdvanceRetainedStrategy(previous.Composition, nil); err != nil {
			return zero, empty, err
		}
		if err := ctx.Err(); err != nil {
			return zero, empty, err
		}
		return expected, initial, nil
	}
	policy, err := ComposeOriginalStrategicPolicy(ctx, program, previous.PersonalityID, facts)
	if err != nil {
		return zero, empty, err
	}
	if policy.Selection.Incomplete {
		return zero, empty, ErrOriginalStrategicObservationIncomplete
	}
	overlays := make([]string, len(policy.Selection.States))
	for i, state := range policy.Selection.States {
		overlays[i] = state.Strategy
	}
	composition, strategy, err := program.AdvanceRetainedStrategy(previous.Composition, overlays)
	if err != nil {
		return zero, empty, err
	}
	if err := ctx.Err(); err != nil {
		return zero, empty, err
	}
	policy.Strategy = strategy
	return RetainedOriginalStrategicPolicy{PersonalityID: expected.PersonalityID, Composition: composition}, policy, nil
}
