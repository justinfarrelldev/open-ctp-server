package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

// Exact indexed parent lookup. Actor filtering precedes row_number; token
// filtering follows it so rejection ordinals stay actor-relative. LIMIT2 proves
// duplicates without returning an unbounded family. Oversized facts become null
// and fail admission, never a successful truncated proof.
const evidenceFactsSQL = `COALESCE((SELECT jsonb_agg(jsonb_build_object('actor_ordinal', hit.actor_ordinal, 'observation', hit.observation) ORDER BY hit.actor_ordinal)
 FROM (SELECT numbered.actor_ordinal,
   CASE WHEN octet_length(numbered.fact::text) <= 65536 THEN numbered.fact - 'ordinal' ELSE NULL END AS observation
 FROM (SELECT row_number() OVER (ORDER BY scoped.source_ordinal)-1 AS actor_ordinal, scoped.fact
   FROM jsonb_array_elements(CASE WHEN jsonb_typeof(p.payload_json->'ai_observations'->'FAMILY')='array'
     THEN p.payload_json->'ai_observations'->'FAMILY' ELSE '[]'::jsonb END)
     WITH ORDINALITY AS scoped(fact,source_ordinal)
   WHERE scoped.fact->>'player_id'=$2) AS numbered
 WHERE TOKEN = $4 ORDER BY numbered.actor_ordinal LIMIT 2) AS hit),'[]'::jsonb)::text`

var selectAIEvidenceParentQuery = `SELECT p.sequence,p.revision,
 COALESCE(p.payload_json->>'schema_version','') AS event_schema,
 COALESCE(p.payload_json->>'sequence','') AS event_sequence,
 COALESCE(p.payload_json->'ai_observations'->>'schema','') AS schema,
 COALESCE(p.payload_json->'ai_observations'->>'game_id','') AS game_id,
 COALESCE(p.payload_json->'ai_observations'->>'rules_hash','') AS rules_hash,
 COALESCE(p.payload_json->'ai_observations'->>'catalog_hash','') AS catalog_hash,
 COALESCE(p.payload_json->'ai_observations'->>'ordinary_body_schema','') AS body_schema,
 COALESCE(p.payload_json->'ai_observations'->>'rejection_schema','') AS rejection_schema,
 ` + strings.NewReplacer("FAMILY", "ordinary_bodies", "TOKEN", "numbered.fact->>'command_id'").Replace(evidenceFactsSQL) + ` AS bodies_json,
 ` + strings.NewReplacer("FAMILY", "rejections", "TOKEN", "numbered.fact->'notification'->>'command_id'").Replace(evidenceFactsSQL) + ` AS rejections_json
 FROM gameplay_events AS p WHERE p.game_id=$1 AND p.sequence=$3 LIMIT 2`

type AIEvidenceParent struct {
	Sequence        int64  `db:"sequence"`
	Revision        int64  `db:"revision"`
	EventSchema     string `db:"event_schema"`
	EventSequence   string `db:"event_sequence"`
	Schema          string `db:"schema"`
	GameID          string `db:"game_id"`
	RulesHash       string `db:"rules_hash"`
	CatalogHash     string `db:"catalog_hash"`
	BodySchema      string `db:"body_schema"`
	RejectionSchema string `db:"rejection_schema"`
	BodiesJSON      []byte `db:"bodies_json"`
	RejectionsJSON  []byte `db:"rejections_json"`
}

// LoadAIEvidenceParent is transaction-only. The command gateway retains its
// original game/aggregate locks throughout authentication and command commit.
func LoadAIEvidenceParent(ctx context.Context, tx *sqlx.Tx, gameID int64, actor string, sequence int64, commandID string) (AIEvidenceParent, error) {
	var zero AIEvidenceParent
	if ctx == nil || tx == nil || gameID < 1 || actor == "" || sequence < 1 || commandID == "" {
		return zero, fmt.Errorf("invalid transactional evidence parent lookup")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	rows, err := tx.QueryxContext(ctx, selectAIEvidenceParentQuery, gameID, actor, sequence, commandID)
	if err != nil {
		return zero, err
	}
	defer rows.Close()
	count := 0
	var parent AIEvidenceParent
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		count++
		if count > 1 {
			return zero, fmt.Errorf("duplicate actual evidence parent")
		}
		if err := rows.StructScan(&parent); err != nil {
			return zero, err
		}
		if len(parent.BodiesJSON)+len(parent.RejectionsJSON) > MaxAIObservationReadBytes {
			return zero, fmt.Errorf("actual evidence parent exceeds byte bound")
		}
	}
	if err := rows.Err(); err != nil {
		return zero, err
	}
	if count != 1 {
		return zero, fmt.Errorf("actual evidence parent unavailable")
	}
	return parent, nil
}
