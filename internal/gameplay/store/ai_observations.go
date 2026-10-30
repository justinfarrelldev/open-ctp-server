package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const MaxAIObservationWindowRows = 32
const MaxAIObservationPageEntries = 128
const MaxAIObservationReadBytes = 8 << 20

// Filter to the actor BEFORE numbering. Neither canonical foreign facts nor
// their global array ordinals leave this query. LIMIT+1 permits exact partial-
// parent continuation without dropping facts at a page boundary.
const selectAIObservationWindowQuery = `WITH parent_window AS (
 SELECT sequence, revision, payload_json
 FROM gameplay_events
 WHERE game_id = $1 AND sequence >= $3 AND sequence <= $4
 ORDER BY sequence ASC
 LIMIT $5
)
SELECT p.sequence, p.revision,
 COALESCE(p.payload_json->>'sequence', '') AS event_sequence,
 COALESCE(jsonb_typeof(p.payload_json->'ai_observations'), '') AS batch_kind,
 COALESCE(jsonb_typeof(p.payload_json->'ai_observations'->'cities'), '') AS cities_kind,
 COALESCE(p.payload_json->'ai_observations'->>'schema', '') AS schema,
 COALESCE(p.payload_json->'ai_observations'->>'game_id', '') AS game_id,
 COALESCE(p.payload_json->'ai_observations'->>'rules_hash', '') AS rules_hash,
 COALESCE(p.payload_json->'ai_observations'->>'catalog_hash', '') AS catalog_hash,
 NOT EXISTS (SELECT 1 FROM jsonb_array_elements(CASE
   WHEN jsonb_typeof(p.payload_json->'ai_observations'->'cities') = 'array'
   THEN p.payload_json->'ai_observations'->'cities' ELSE '[]'::jsonb END) AS scoped(fact)
   WHERE jsonb_typeof(scoped.fact) IS DISTINCT FROM 'object'
    OR jsonb_typeof(scoped.fact->'player_id') IS DISTINCT FROM 'string'
    OR COALESCE(scoped.fact->>'player_id', '') = '') AS recipients_valid,
 (SELECT count(*) FROM jsonb_array_elements(CASE
   WHEN jsonb_typeof(p.payload_json->'ai_observations'->'cities') = 'array'
   THEN p.payload_json->'ai_observations'->'cities' ELSE '[]'::jsonb END) AS counted(fact)
   WHERE counted.fact->>'player_id' = $2) AS actor_count,
 COALESCE((SELECT jsonb_agg(jsonb_build_object(
   'actor_ordinal', limited.actor_ordinal,
   'observation', limited.observation) ORDER BY limited.actor_ordinal)
  FROM (
   SELECT filtered.actor_ordinal, filtered.observation
   FROM (
    SELECT row_number() OVER (ORDER BY city.source_ordinal) - 1 AS actor_ordinal,
     city.fact - 'ordinal' AS observation
    FROM jsonb_array_elements(CASE
     WHEN jsonb_typeof(p.payload_json->'ai_observations'->'cities') = 'array'
     THEN p.payload_json->'ai_observations'->'cities' ELSE '[]'::jsonb END)
     WITH ORDINALITY AS city(fact, source_ordinal)
    WHERE city.fact->>'player_id' = $2
   ) AS filtered
   WHERE p.sequence > $6 OR filtered.actor_ordinal > $7
   ORDER BY filtered.actor_ordinal ASC
   LIMIT $8
  ) AS limited), '[]'::jsonb)::text AS entries_json
FROM parent_window AS p
ORDER BY p.sequence ASC`

type AIObservationWindowRow struct {
	Sequence        int64  `db:"sequence"`
	Revision        int64  `db:"revision"`
	EventSequence   string `db:"event_sequence"`
	BatchKind       string `db:"batch_kind"`
	CitiesKind      string `db:"cities_kind"`
	Schema          string `db:"schema"`
	GameID          string `db:"game_id"`
	RulesHash       string `db:"rules_hash"`
	CatalogHash     string `db:"catalog_hash"`
	RecipientsValid bool   `db:"recipients_valid"`
	ActorCount      int64  `db:"actor_count"`
	EntriesJSON     []byte `db:"entries_json"`
}

// AIObservationWindow is canonical-side only. Service must verify pins, parent
// continuity, actor/ordinal/entry admission before exposing any controller DTO.
func (s *Store) AIObservationWindow(ctx context.Context, gameID int64, playerID string, start, through, afterSequence int64, afterOrdinal, entryLimit int) ([]AIObservationWindowRow, error) {
	return s.aiObservationWindow(ctx, selectAIObservationWindowQuery, gameID, playerID, start, through, afterSequence, afterOrdinal, entryLimit)
}

// Closed family variants share the SAME bounded/filter-before-number query and
// row envelope. CitiesKind is the historical internal column alias for the
// selected family shape, not a claim that production facts are city events.
var selectAIProductionWindowQuery = strings.NewReplacer("->'cities'", "->'production'", "->>'schema'", "->>'production_schema'").Replace(selectAIObservationWindowQuery)

func (s *Store) AIProductionWindow(ctx context.Context, gameID int64, playerID string, start, through, afterSequence int64, afterOrdinal, entryLimit int) ([]AIObservationWindowRow, error) {
	return s.aiObservationWindow(ctx, selectAIProductionWindowQuery, gameID, playerID, start, through, afterSequence, afterOrdinal, entryLimit)
}

var selectAIRejectionWindowQuery = strings.NewReplacer("->'cities'", "->'rejections'", "->>'schema'", "->>'rejection_schema'").Replace(selectAIObservationWindowQuery)

func (s *Store) AIRejectionWindow(ctx context.Context, gameID int64, playerID string, start, through, afterSequence int64, afterOrdinal, entryLimit int) ([]AIObservationWindowRow, error) {
	return s.aiObservationWindow(ctx, selectAIRejectionWindowQuery, gameID, playerID, start, through, afterSequence, afterOrdinal, entryLimit)
}

func (s *Store) aiObservationWindow(ctx context.Context, query string, gameID int64, playerID string, start, through, afterSequence int64, afterOrdinal, entryLimit int) ([]AIObservationWindowRow, error) {
	if ctx == nil {
		return nil, errors.New("AI observation history requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("gameplay store requires a database")
	}
	if gameID < 1 || strings.TrimSpace(playerID) == "" || start < 1 || through < start || afterSequence < 0 || afterSequence > through || afterOrdinal < -1 || entryLimit < 1 || entryLimit > MaxAIObservationPageEntries {
		return nil, errors.New("invalid AI observation history window")
	}
	rows, err := s.db.QueryxContext(ctx, query, gameID, playerID, start, through, MaxAIObservationWindowRows, afterSequence, afterOrdinal, entryLimit+1)
	if err != nil {
		return nil, fmt.Errorf("reading AI observation history: %w", err)
	}
	defer rows.Close()
	result := make([]AIObservationWindowRow, 0, MaxAIObservationWindowRows)
	bytes := 0
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var row AIObservationWindowRow
		if err := rows.StructScan(&row); err != nil {
			return nil, err
		}
		if len(result) >= MaxAIObservationWindowRows || len(row.EntriesJSON) > MaxAIObservationReadBytes-bytes {
			return nil, errors.New("AI observation history exceeds read bound")
		}
		bytes += len(row.EntriesJSON)
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
