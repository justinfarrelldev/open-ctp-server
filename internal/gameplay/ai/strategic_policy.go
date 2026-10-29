package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OriginalStrategicPolicy struct {
	CatalogHash, PersonalityID string
	PersonalityOrdinal         int
	Selection                  retail.StrategicSelection
	Strategy                   *rules.OriginalAIEffectiveRecord
}

// ComposeOriginalStrategicPolicy connects the admitted personality/native ordinal
// and all source strategic callbacks to generated strategy inheritance/merge.
// The facts' Personality field is replaced by pinned data, never trusted as a
// competing personality override. This read-only component neither activates a
// policy nor writes private memory or ordinary commands.
func ComposeOriginalStrategicPolicy(ctx context.Context, program *rules.OriginalAIProgram, personalityID string, facts retail.StrategicObservation) (OriginalStrategicPolicy, error) {
	if ctx == nil {
		return OriginalStrategicPolicy{}, fmt.Errorf("strategic policy requires context")
	}
	if err := ctx.Err(); err != nil {
		return OriginalStrategicPolicy{}, err
	}
	indexed, known := program.Record("Personality", personalityID)
	if !known {
		return OriginalStrategicPolicy{}, fmt.Errorf("strategic personality is unavailable")
	}
	has := func(group, flag string) bool {
		for _, field := range indexed.Record.Fields {
			if !strings.EqualFold(field.Key, group) {
				continue
			}
			for _, value := range field.Values {
				if strings.EqualFold(value, flag) {
					return true
				}
			}
		}
		return false
	}
	facts.Personality = retail.StrategicPersonality{
		Barbarian:          indexed.Ordinal == 0,
		Scientist:          has("Discovery", "Scientist"),
		Military:           has("Discovery", "Military"),
		Economic:           has("Discovery", "Economic"),
		Ecotopian:          has("Discovery", "Ecotopian"),
		Diplomatic:         has("Discovery", "Diplomatic"),
		ExpansionMinimum:   has("Expansion", "Minimum"),
		ExpansionMaximum:   has("Expansion", "Maximum"),
		ExplorationMinimal: has("Exploration", "Minimal"),
		ExplorationMedium:  has("Exploration", "Medium"),
		ExplorationWide:    has("Exploration", "Wide"),
		Aggressive:         has("Conquest", "Agressive"),
		Chaotic:            has("Trustworthiness", "Chaotic"),
		Evil:               has("Alignment", "Evil"),
	}
	selection, err := retail.SelectStrategicStates(ctx, facts)
	if err != nil {
		return OriginalStrategicPolicy{}, err
	}
	overlays := make([]string, len(selection.States))
	for index, state := range selection.States {
		overlays[index] = state.Strategy
	}
	if err := ctx.Err(); err != nil {
		return OriginalStrategicPolicy{}, err
	}
	strategy, err := program.Strategy(selection.Base, overlays)
	if err != nil {
		return OriginalStrategicPolicy{}, err
	}
	return OriginalStrategicPolicy{CatalogHash: program.ContentHash(), PersonalityID: indexed.Record.ID, PersonalityOrdinal: indexed.Ordinal, Selection: selection, Strategy: strategy}, nil
}
