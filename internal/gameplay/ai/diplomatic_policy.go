package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OriginalDiplomaticPolicy struct {
	CatalogHash, PersonalityID string
	PersonalityOrdinal         int
	Selection                  retail.DiplomaticStateSelection
	Diplomacy                  *rules.OriginalAIEffectiveRecord
}

func originalDiplomaticTraits(program *rules.OriginalAIProgram, personalityID string) (rules.OriginalAIIndexedRecord, retail.DiplomaticPersonality, error) {
	record, known := program.Record("Personality", personalityID)
	if !known {
		return rules.OriginalAIIndexedRecord{}, retail.DiplomaticPersonality{}, fmt.Errorf("diplomatic personality is unavailable")
	}
	has := originalPersonalityPredicate(record.Record)
	traits := retail.DiplomaticPersonality{
		Aggressive:       has("Conquest", "Agressive"),
		ConquestNeutral:  has("Conquest", "Neutral"),
		Passive:          has("Conquest", "Passive"),
		Good:             has("Alignment", "Good"),
		AlignmentNeutral: has("Alignment", "Neutral"),
		Evil:             has("Alignment", "Evil"),
		Chaotic:          has("Trustworthiness", "Chaotic"),
		Lawful:           has("Trustworthiness", "Lawful"),
		Military:         has("Discovery", "Military"),
		Diplomatic:       has("Discovery", "Diplomatic"),
		Economic:         has("Discovery", "Economic"),
	}
	return record, traits, nil
}

// ComputeOriginalDiplomaticWarDesire uses the same pinned personality as state
// composition. The complete driver must retain this result at its source cache
// boundary, not silently reorder a fresh computation into a later callback.
func ComputeOriginalDiplomaticWarDesire(ctx context.Context, program *rules.OriginalAIProgram, personalityID string, facts retail.DiplomaticWarFacts) (retail.DiplomaticDecision, error) {
	if ctx == nil {
		return retail.DiplomaticDecision{}, fmt.Errorf("diplomatic war policy requires context")
	}
	if err := ctx.Err(); err != nil {
		return retail.DiplomaticDecision{}, err
	}
	_, personality, err := originalDiplomaticTraits(program, personalityID)
	if err != nil {
		return retail.DiplomaticDecision{}, err
	}
	return retail.ComputeDiplomaticWarDesire(ctx, personality, facts)
}

// ComposeOriginalDiplomaticPolicy connects source state callbacks to exact
// admitted inheritance/merge. Supplied competing personality flags are replaced
// by pinned data. It does not mutate the agreement matrix, memory, resources or
// RNG and cannot activate a controller or independently submit a diplomatic order.
func ComposeOriginalDiplomaticPolicy(ctx context.Context, program *rules.OriginalAIProgram, personalityID string, facts retail.DiplomaticStateObservation) (OriginalDiplomaticPolicy, error) {
	if ctx == nil {
		return OriginalDiplomaticPolicy{}, fmt.Errorf("diplomatic policy requires context")
	}
	if err := ctx.Err(); err != nil {
		return OriginalDiplomaticPolicy{}, err
	}
	indexed, personality, err := originalDiplomaticTraits(program, personalityID)
	if err != nil {
		return OriginalDiplomaticPolicy{}, err
	}
	facts.Personality = personality
	selection, err := retail.SelectDiplomaticState(ctx, facts)
	if err != nil {
		return OriginalDiplomaticPolicy{}, err
	}
	if err := ctx.Err(); err != nil {
		return OriginalDiplomaticPolicy{}, err
	}
	diplomacy, err := program.Diplomacy(selection.State)
	if err != nil {
		return OriginalDiplomaticPolicy{}, err
	}
	return OriginalDiplomaticPolicy{CatalogHash: program.ContentHash(), PersonalityID: indexed.Record.ID, PersonalityOrdinal: indexed.Ordinal, Selection: selection, Diplomacy: diplomacy}, nil
}
