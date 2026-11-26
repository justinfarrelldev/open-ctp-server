package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

// Intermediate headers satisfy the per-revision database guard without
// rewriting the TOASTed world. They are never committed with stale JSON.
const advanceBatchRevisionQuery = `UPDATE world_turn_heads SET revision=revision+1,last_event_sequence=$1 WHERE game_id=$2 AND state_schema_version=1 AND revision=$3`

// CommandBatch is confined to one transaction holding the game's locks. The
// caller must roll back on ANY error and Flush before committing. Receipts,
// event evidence and outbox rows are staged per command, so later commands
// in the same transaction can consult their real predecessors.
type CommandBatch struct {
	tx               *sqlx.Tx
	gameID, revision int64
	baseJSON         []byte
	pending          *Aggregate
	encodeWorld      func() ([]byte, error)
	closed           bool
}

func NewCommandBatch(tx *sqlx.Tx, base Aggregate) *CommandBatch {
	return &CommandBatch{tx: tx, gameID: base.GameID, revision: base.Revision, baseJSON: base.CanonicalStateJSON}
}

// Append records evidence immediately. The caller supplies an admitted world
// encoder, not serialized world bytes, and keeps its frontier immutable.
func (b *CommandBatch) Append(ctx context.Context, expected int64, after Aggregate, encodeWorld func() ([]byte, error), r CommandReceipt, events []Event, steps ...AIExplorationStep) (err error) {
	if b.closed || b.tx == nil || expected != b.revision || after.GameID != b.gameID {
		return ErrStaleRevision
	}
	defer func() {
		if err != nil {
			b.closed = true
		}
	}()
	if err = ctx.Err(); err != nil {
		return err
	}
	if encodeWorld == nil || after.CanonicalStateJSON != nil {
		return fmt.Errorf("batched world requires a deferred encoding")
	}
	if err = validateAggregateHeader(after); err != nil {
		return err
	}
	if err = validateAggregateRuleset(after.Ruleset); err != nil {
		return err
	}
	if err = validateCommandHistory(expected, after, r, events, steps); err != nil {
		return err
	}
	if p := b.pending; p != nil {
		res, e := b.tx.ExecContext(ctx, advanceBatchRevisionQuery, p.LastEventSequence, p.GameID, p.Revision-1)
		if e != nil {
			return fmt.Errorf("advancing batched revision: %w", e)
		}
		rows, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if rows != 1 {
			return ErrStaleRevision
		}
	}
	if err = writeCommandHistory(ctx, b.tx, r, events, steps); err != nil {
		return err
	}
	b.pending = &after
	b.encodeWorld = encodeWorld
	b.revision = after.Revision
	return nil
}

// Flush returns the admitted world bytes for post-commit publication only.
func (b *CommandBatch) Flush(ctx context.Context) ([]byte, error) {
	if b.closed {
		return nil, ErrStaleRevision
	}
	b.closed = true
	if p := b.pending; p != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		body, err := b.encodeWorld()
		if err != nil {
			return nil, fmt.Errorf("encoding batched gameplay state: %w", err)
		}
		p.CanonicalStateJSON = body
		if err := writeChangedParts(ctx, b.tx, b.baseJSON, *p, p.Revision-1); err != nil {
			return nil, err
		}
		return body, nil
	}
	return nil, ctx.Err()
}

const writeStatePatchQuery = `WITH advanced AS (UPDATE world_turn_heads SET revision=revision+1,last_event_sequence=$2,updated_at=NOW() WHERE game_id=$3 AND state_schema_version=1 AND revision=$4 RETURNING game_id) SELECT public.gameplay_apply_state_parts(game_id,$1::jsonb) FROM advanced`

func writeChangedParts(ctx context.Context, tx *sqlx.Tx, base []byte, after Aggregate, expected int64) error {
	before, err := stateparts.Split(base)
	if err != nil {
		return err
	}
	next, err := stateparts.Split(after.CanonicalStateJSON)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(stateparts.Diff(before, next))
	if err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, writeStatePatchQuery, payload, after.LastEventSequence, after.GameID, expected)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrStaleRevision
	}
	return nil
}
