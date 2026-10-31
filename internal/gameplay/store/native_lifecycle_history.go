package store

import (
	"context"
	"strings"
)

var selectNativeLifecycleWindowQuery = strings.NewReplacer("->'cities'", "->'lifecycle'", "->>'schema'", "->>'lifecycle_schema'").Replace(selectAIObservationWindowQuery)

func (s *Store) NativeLifecycleWindow(ctx context.Context, gameID int64, playerID string, start, through, afterSequence int64, afterOrdinal, entryLimit int) ([]AIObservationWindowRow, error) {
	return s.aiObservationWindow(ctx, selectNativeLifecycleWindowQuery, gameID, playerID, start, through, afterSequence, afterOrdinal, entryLimit)
}
