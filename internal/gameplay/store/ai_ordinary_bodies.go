package store

import (
	"context"
	"strings"
)

// The SQL admits only a closed metadata family. The shared window filters to
// this actor BEFORE assigning ordinals; foreign counts/payloads never leave it.
var selectAIOrdinaryBodyWindowQuery = strings.NewReplacer("->'cities'", "->'ordinary_bodies'", "->>'schema'", "->>'ordinary_body_schema'").Replace(selectAIObservationWindowQuery)

func (s *Store) AIOrdinaryBodyWindow(ctx context.Context, gameID int64, playerID string, start, through, afterSequence int64, afterOrdinal, limit int) ([]AIObservationWindowRow, error) {
	return s.aiObservationWindow(ctx, selectAIOrdinaryBodyWindowQuery, gameID, playerID, start, through, afterSequence, afterOrdinal, limit)
}
