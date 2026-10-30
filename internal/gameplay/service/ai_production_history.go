package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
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
func admitProductionHistoryRow(row store.AIObservationWindowRow, scope ai.ProductionHistoryPage, turn, limit int) ([]engine.AIProductionObservation, bool, error) {
	if !row.RecipientsValid || row.ActorCount < 0 || row.ActorCount > math.MaxInt32 {
		return nil, false, fmt.Errorf("invalid production recipient/count envelope")
	}
	switch row.BatchKind {
	case "", "null":
		if row.ActorCount != 0 || row.CitiesKind != "" {
			return nil, false, fmt.Errorf("invalid absent production batch")
		}
	case "object": // An older city-only batch legitimately omits the production family.
		if row.CitiesKind != "array" && !(row.CitiesKind == "" && row.ActorCount == 0) {
			return nil, false, fmt.Errorf("invalid production family shape")
		}
	default:
		return nil, false, fmt.Errorf("invalid production batch kind")
	}
	if row.ActorCount > 0 && (row.Schema != engine.AIProductionObservationVersion || row.GameID != strconv.FormatInt(scope.GameID, 10) || row.RulesHash != scope.RulesHash || row.CatalogHash != scope.CatalogHash) {
		return nil, false, fmt.Errorf("production history identity/version mismatch")
	}
	first := int64(0)
	if row.Sequence == scope.From.Sequence && scope.From.ActorOrdinal >= 0 {
		if int64(scope.From.ActorOrdinal) >= row.ActorCount {
			return nil, false, fmt.Errorf("production cursor exceeds actor entries")
		}
		first = int64(scope.From.ActorOrdinal) + 1
	}
	var entries []actorCityHistoryWire
	if err := decodeCityHistoryJSON(row.EntriesJSON, &entries); err != nil || entries == nil {
		return nil, false, fmt.Errorf("invalid production entries envelope")
	}
	if int64(len(entries)) != min(row.ActorCount-first, int64(limit+1)) {
		return nil, false, fmt.Errorf("production entry prefix is incomplete")
	}
	facts := make([]engine.AIProductionObservation, len(entries))
	for i, entry := range entries {
		if entry.ActorOrdinal == nil || *entry.ActorOrdinal != first+int64(i) {
			return nil, false, fmt.Errorf("invalid actor-relative production ordinal")
		}
		fact, err := admitActorProductionFact(entry.Observation, scope.PlayerID, int(*entry.ActorOrdinal), turn)
		if err != nil {
			return nil, false, err
		}
		facts[i] = fact
	}
	return facts, first+int64(len(entries)) == row.ActorCount, nil
}

// ProductionObservationHistory exposes only this authorized actor's accepted
// queue insertions through a fixed frontier. Read/validation never advances work
// or demand; consumers must couple cursor/debits to a later ordinary command.
func (g *AIGateway) ProductionObservationHistory(ctx context.Context, gameID int64, playerID string, through int64, after ai.ProductionHistoryCursor, limit int) (ai.ProductionHistoryPage, error) {
	if ctx == nil {
		return ai.ProductionHistoryPage{}, fmt.Errorf("production history requires context")
	}
	if err := ctx.Err(); err != nil {
		return ai.ProductionHistoryPage{}, err
	}
	if through < 0 || after.Sequence < 0 || after.Sequence > through || after.ActorOrdinal < -1 || int64(after.ActorOrdinal) > math.MaxInt32 || after.Sequence == 0 && after.ActorOrdinal != -1 || limit < 1 || limit > store.MaxAIObservationPageEntries {
		return ai.ProductionHistoryPage{}, commandError(400, "invalid private production cursor/window")
	}
	state, err := g.readAIState(ctx, gameID, playerID)
	if err != nil {
		return ai.ProductionHistoryPage{}, err
	}
	player, known := statePlayer(state, playerID)
	if !known || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive {
		return ai.ProductionHistoryPage{}, commandError(403, "production history requires its active server actor")
	}
	if state.Terminal.Ended {
		return ai.ProductionHistoryPage{}, ai.ErrTerminal
	}
	if state.AIControl == nil || state.AIControl.Version != engine.AIControllerVersion {
		return ai.ProductionHistoryPage{}, commandError(422, "production history policy unsupported")
	}
	if through > state.EventSequence {
		return ai.ProductionHistoryPage{}, commandError(409, "production frontier is in the future")
	}
	page := ai.ProductionHistoryPage{Schema: ai.ProductionHistoryPageVersion, GameID: gameID, PlayerID: playerID, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, ThroughSequence: through, From: after, Next: after, Production: []ai.ProductionHistoryEntry{}}
	if after.Sequence == through && after.ActorOrdinal == -1 {
		page.Complete = true
		return page, nil
	}
	start := after.Sequence
	if after.ActorOrdinal == -1 {
		start++
	}
	rows, err := g.service.store.AIProductionWindow(ctx, gameID, playerID, start, through, after.Sequence, after.ActorOrdinal, limit)
	if err != nil {
		return ai.ProductionHistoryPage{}, err
	}
	if err := validateCityHistoryWindow(rows, start, through, state.Revision); err != nil {
		if err == ai.ErrCityHistoryGap {
			err = ai.ErrProductionHistoryGap
		}
		return ai.ProductionHistoryPage{}, err
	}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return ai.ProductionHistoryPage{}, err
		}
		facts, exhausted, err := admitProductionHistoryRow(row, page, state.Phase.Turn, limit)
		if err != nil {
			return ai.ProductionHistoryPage{}, err
		}
		for _, fact := range facts {
			if len(page.Production) == limit {
				return page, nil
			}
			page.Production = append(page.Production, ai.ProductionHistoryEntry{Sequence: row.Sequence, Revision: row.Revision, Observation: fact})
			page.Next = ai.ProductionHistoryCursor{Sequence: row.Sequence, ActorOrdinal: fact.Ordinal}
		}
		if !exhausted {
			return page, nil
		}
		page.Next = ai.ProductionHistoryCursor{Sequence: row.Sequence, ActorOrdinal: -1}
	}
	page.Complete = page.Next.Sequence == through && page.Next.ActorOrdinal == -1
	return page, nil
}
