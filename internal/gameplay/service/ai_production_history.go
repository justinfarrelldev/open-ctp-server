package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func admitActorProductionFact(raw json.RawMessage, actor string, ordinal, turn int) (engine.AIProductionObservation, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return engine.AIProductionObservation{}, fmt.Errorf("invalid owned production history object")
	}
	if _, global := fields["ordinal"]; global {
		return engine.AIProductionObservation{}, fmt.Errorf("global production ordinal crossed actor boundary")
	}
	for _, key := range []string{"turn", "player_id", "city_id", "command_id", "entry_id", "item_id", "item_kind", "cost", "position"} {
		if _, present := fields[key]; !present {
			return engine.AIProductionObservation{}, fmt.Errorf("missing production history field %s", key)
		}
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return engine.AIProductionObservation{}, fmt.Errorf("null production history field")
		}
	}
	var fact engine.AIProductionObservation
	if err := decodeCityHistoryJSON(raw, &fact); err != nil {
		return fact, err
	}
	if fact.Operation != "" && fact.Operation != "edit" {
		return engine.AIProductionObservation{}, fmt.Errorf("unsupported accepted production operation")
	}
	if fact.PlayerID != actor || fact.Turn < 0 || fact.Turn > turn || fact.Cost < 0 || int64(fact.Cost) > math.MaxInt32 || fact.Position < 0 || fact.Position >= engine.MaxProductionQueueEntries {
		return engine.AIProductionObservation{}, fmt.Errorf("foreign/invalid production history values")
	}
	for _, id := range []string{fact.CityID, fact.CommandID, fact.EntryID, fact.ItemID} {
		if strings.TrimSpace(id) == "" {
			return engine.AIProductionObservation{}, fmt.Errorf("empty accepted production reference")
		}
	}
	switch fact.ItemKind {
	case engine.ProductionUnit, engine.ProductionBuilding, engine.ProductionWonder, engine.ProductionInfrastructure, engine.ProductionCapitalization:
	default:
		return engine.AIProductionObservation{}, fmt.Errorf("unknown accepted production kind")
	}
	fact.Ordinal = ordinal
	return fact, nil
}
func (g *AIGateway) productionHistoryFamily() actorHistoryFamily[engine.AIProductionObservation] {
	return actorHistoryFamily[engine.AIProductionObservation]{schema: engine.AIProductionObservationVersion, gap: ai.ErrProductionHistoryGap,
		admit: func(raw []byte, actor string, ordinal, turn int) (engine.AIProductionObservation, error) {
			return admitActorProductionFact(raw, actor, ordinal, turn)
		},
		window: func(ctx context.Context, id int64, actor string, start, end, seq int64, ord, bound int) ([]store.AIObservationWindowRow, error) {
			return g.service.store.AIProductionWindow(ctx, id, actor, start, end, seq, ord, bound)
		}}
}
func admitProductionHistoryRow(row store.AIObservationWindowRow, scope ai.ProductionHistoryPage, turn, limit int) ([]engine.AIProductionObservation, bool, error) {
	family := actorHistoryFamily[engine.AIProductionObservation]{schema: engine.AIProductionObservationVersion, admit: func(raw []byte, actor string, ordinal, turn int) (engine.AIProductionObservation, error) {
		return admitActorProductionFact(raw, actor, ordinal, turn)
	}}
	entries, exhausted, err := admitActorHistoryRow(row, actorHistoryScope{GameID: scope.GameID, PlayerID: scope.PlayerID, RulesHash: scope.RulesHash, CatalogHash: scope.CatalogHash, ThroughSequence: scope.ThroughSequence, From: actorHistoryCursor{Sequence: scope.From.Sequence, ActorOrdinal: scope.From.ActorOrdinal}}, turn, limit, family)
	if err != nil {
		return nil, false, err
	}
	facts := make([]engine.AIProductionObservation, len(entries))
	for n, entry := range entries {
		facts[n] = entry.Observation
	}
	return facts, exhausted, nil
}

// ProductionObservationHistory exposes only this authorized actor's accepted
// queue insertions through a fixed frontier. Reads never advance work or demand.
func (g *AIGateway) ProductionObservationHistory(ctx context.Context, gameID int64, playerID string, through int64, after ai.ProductionHistoryCursor, limit int) (ai.ProductionHistoryPage, error) {
	result, err := readActorHistory(ctx, g, gameID, playerID, through, actorHistoryCursor{Sequence: after.Sequence, ActorOrdinal: after.ActorOrdinal}, limit, g.productionHistoryFamily())
	if err != nil {
		return ai.ProductionHistoryPage{}, err
	}
	page := ai.ProductionHistoryPage{Schema: ai.ProductionHistoryPageVersion, GameID: result.Scope.GameID, PlayerID: result.Scope.PlayerID, RulesHash: result.Scope.RulesHash, CatalogHash: result.Scope.CatalogHash, ThroughSequence: through, From: after, Next: ai.ProductionHistoryCursor{Sequence: result.Next.Sequence, ActorOrdinal: result.Next.ActorOrdinal}, Complete: result.Complete, Production: []ai.ProductionHistoryEntry{}}
	for _, entry := range result.Entries {
		page.Production = append(page.Production, ai.ProductionHistoryEntry{Sequence: entry.Sequence, Revision: entry.Revision, Observation: entry.Observation})
	}
	return page, nil
}
