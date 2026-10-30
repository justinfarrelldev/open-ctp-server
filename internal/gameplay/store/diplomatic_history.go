package store

import (
	"context"
	"strings"
)

var selectAIDiplomaticWindowQuery = strings.NewReplacer("->'cities'", "->'diplomacy'", "->>'schema'", "->>'diplomacy_schema'").Replace(selectAIObservationWindowQuery)

func (s *Store) AIDiplomaticWindow(ctx context.Context, gameID int64, playerID string, start, through, afterSequence int64, afterOrdinal, entryLimit int) ([]AIObservationWindowRow, error) {
	return s.aiObservationWindow(ctx, selectAIDiplomaticWindowQuery, gameID, playerID, start, through, afterSequence, afterOrdinal, entryLimit)
}
