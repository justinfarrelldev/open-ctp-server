package store

import (
	"context"
	"strings"
)

var selectAIPhysicalBodyWindowQuery = strings.NewReplacer("->'cities'", "->'physical_bodies'", "->>'schema'", "->>'physical_body_schema'").Replace(selectAIObservationWindowQuery)

func (s *Store) AIPhysicalBodyWindow(ctx context.Context, gameID int64, playerID string, start, through, afterSequence int64, afterOrdinal, entryLimit int) ([]AIObservationWindowRow, error) {
	return s.aiObservationWindow(ctx, selectAIPhysicalBodyWindowQuery, gameID, playerID, start, through, afterSequence, afterOrdinal, entryLimit)
}
