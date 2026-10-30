package service

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// Internal transport only: public families deliberately retain distinct cursor
// types. Closed descriptors keep SQL family selection outside caller authority.
type actorHistoryCursor struct {
	Sequence     int64
	ActorOrdinal int
}
type actorHistoryScope struct {
	GameID                           int64
	PlayerID, RulesHash, CatalogHash string
	ThroughSequence                  int64
	From                             actorHistoryCursor
}
type actorHistoryEntry[T any] struct {
	Sequence, Revision int64
	Ordinal            int
	Observation        T
}
type actorHistoryResult[T any] struct {
	Scope    actorHistoryScope
	Next     actorHistoryCursor
	Complete bool
	Entries  []actorHistoryEntry[T]
}
type actorHistoryFamily[T any] struct {
	// Optional new-family admission uses the SAME canonical snapshot as the
	// frontier/actor gate, never a racy independent preliminary state read.
	authorize func(engine.State) error
	schema    string
	gap       error
	window    func(context.Context, int64, string, int64, int64, int64, int, int) ([]store.AIObservationWindowRow, error)
	admit     func([]byte, string, int, int) (T, error)
}

func admitActorHistoryRow[T any](row store.AIObservationWindowRow, scope actorHistoryScope, turn, limit int, family actorHistoryFamily[T]) ([]actorHistoryEntry[T], bool, error) {
	if !row.RecipientsValid || row.ActorCount < 0 || row.ActorCount > math.MaxInt32 {
		return nil, false, fmt.Errorf("invalid actor history recipient/count envelope")
	}
	switch row.BatchKind {
	case "", "null":
		if row.ActorCount != 0 || row.CitiesKind != "" {
			return nil, false, fmt.Errorf("invalid absent actor history batch")
		}
	case "object":
		if row.CitiesKind != "array" && !(row.CitiesKind == "" && row.ActorCount == 0) {
			return nil, false, fmt.Errorf("invalid actor history family shape")
		}
	default:
		return nil, false, fmt.Errorf("invalid actor history batch kind")
	}
	if row.ActorCount > 0 && (row.Schema != family.schema || row.GameID != strconv.FormatInt(scope.GameID, 10) || row.RulesHash != scope.RulesHash || row.CatalogHash != scope.CatalogHash) {
		return nil, false, fmt.Errorf("actor history identity/version mismatch")
	}
	first := int64(0)
	if row.Sequence == scope.From.Sequence && scope.From.ActorOrdinal >= 0 {
		if int64(scope.From.ActorOrdinal) >= row.ActorCount {
			return nil, false, fmt.Errorf("actor history cursor exceeds entries")
		}
		first = int64(scope.From.ActorOrdinal) + 1
	}
	var entries []actorCityHistoryWire
	if err := decodeCityHistoryJSON(row.EntriesJSON, &entries); err != nil || entries == nil {
		return nil, false, fmt.Errorf("invalid actor history entries envelope")
	}
	if int64(len(entries)) != min(row.ActorCount-first, int64(limit+1)) {
		return nil, false, fmt.Errorf("actor history entry prefix is incomplete")
	}
	facts := make([]actorHistoryEntry[T], len(entries))
	for n, entry := range entries {
		if entry.ActorOrdinal == nil || *entry.ActorOrdinal != first+int64(n) {
			return nil, false, fmt.Errorf("invalid actor-relative history ordinal")
		}
		ordinal := int(*entry.ActorOrdinal)
		fact, err := family.admit(entry.Observation, scope.PlayerID, ordinal, turn)
		if err != nil {
			return nil, false, err
		}
		facts[n] = actorHistoryEntry[T]{Sequence: row.Sequence, Revision: row.Revision, Ordinal: ordinal, Observation: fact}
	}
	return facts, first+int64(len(entries)) == row.ActorCount, nil
}

func readActorHistory[T any](ctx context.Context, g *AIGateway, gameID int64, playerID string, through int64, after actorHistoryCursor, limit int, family actorHistoryFamily[T]) (actorHistoryResult[T], error) {
	var zero actorHistoryResult[T]
	if ctx == nil {
		return zero, fmt.Errorf("actor history requires context")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if through < 0 || after.Sequence < 0 || after.Sequence > through || after.ActorOrdinal < -1 || int64(after.ActorOrdinal) > math.MaxInt32 || after.Sequence == 0 && after.ActorOrdinal != -1 || limit < 1 || limit > store.MaxAIObservationPageEntries {
		return zero, commandError(400, "invalid private actor history cursor/window")
	}
	state, err := g.readAIState(ctx, gameID, playerID)
	if err != nil {
		return zero, err
	}
	player, known := statePlayer(state, playerID)
	if !known || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive {
		return zero, commandError(403, "actor history requires its active server actor")
	}
	if state.Terminal.Ended {
		return zero, ai.ErrTerminal
	}
	if state.AIControl == nil || state.AIControl.Version != engine.AIControllerVersion {
		return zero, commandError(422, "actor history policy unsupported")
	}
	if through > state.EventSequence {
		return zero, commandError(409, "actor history frontier is in the future")
	}
	if family.authorize != nil {
		if err := family.authorize(state); err != nil {
			return zero, err
		}
	}
	result := actorHistoryResult[T]{Scope: actorHistoryScope{GameID: gameID, PlayerID: playerID, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, ThroughSequence: through, From: after}, Next: after, Entries: []actorHistoryEntry[T]{}}
	if after.Sequence == through && after.ActorOrdinal == -1 {
		result.Complete = true
		return result, nil
	}
	start := after.Sequence
	if after.ActorOrdinal == -1 {
		start++
	}
	rows, err := family.window(ctx, gameID, playerID, start, through, after.Sequence, after.ActorOrdinal, limit)
	if err != nil {
		return zero, err
	}
	if err = validateCityHistoryWindow(rows, start, through, state.Revision); err != nil {
		if err == ai.ErrCityHistoryGap {
			err = family.gap
		}
		return zero, err
	}
	for _, row := range rows {
		if err = ctx.Err(); err != nil {
			return zero, err
		}
		facts, exhausted, err := admitActorHistoryRow(row, result.Scope, state.Phase.Turn, limit, family)
		if err != nil {
			return zero, err
		}
		for _, fact := range facts {
			if len(result.Entries) == limit {
				return result, nil
			}
			result.Entries = append(result.Entries, fact)
			result.Next = actorHistoryCursor{Sequence: row.Sequence, ActorOrdinal: fact.Ordinal}
		}
		if !exhausted {
			return result, nil
		}
		result.Next = actorHistoryCursor{Sequence: row.Sequence, ActorOrdinal: -1}
	}
	result.Complete = result.Next.Sequence == through && result.Next.ActorOrdinal == -1
	return result, nil
}
