package store

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

// CommandBatch is confined to one transaction holding the game's locks. The
// caller must roll back on ANY error and Flush before committing. Receipts,
// event evidence and outbox rows are staged per command, so later commands
// in the same transaction can consult their real predecessors.
type CommandBatch struct {
	tx          *sqlx.Tx
	base        Aggregate
	pending     *Aggregate
	encodeWorld func() (*stateparts.World, error)
	closed      bool
}

func NewCommandBatch(tx *sqlx.Tx, base Aggregate) *CommandBatch {
	return &CommandBatch{tx: tx, base: base}
}

// Append records evidence immediately. The caller supplies an admitted world
// encoder, not serialized world bytes, and keeps its frontier immutable.
func (b *CommandBatch) Append(ctx context.Context, expected int64, after Aggregate, encodeWorld func() (*stateparts.World, error), r CommandReceipt, events []Event, steps ...AIExplorationStep) (err error) {
	predecessor := &b.base
	if b.pending != nil {
		predecessor = b.pending
	}
	defer func() {
		if err != nil {
			b.closed = true
		}
	}()
	if b.closed || b.tx == nil || expected != predecessor.Revision || after.GameID != predecessor.GameID {
		return ErrStaleRevision
	}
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
	if after.LastEventSequence-int64(len(events)) != predecessor.LastEventSequence {
		return fmt.Errorf("batched events must continue from sequence %d", predecessor.LastEventSequence)
	}
	if err = writeCommandHistory(ctx, b.tx, r, events, steps); err != nil {
		return err
	}
	b.pending = &after
	b.encodeWorld = encodeWorld
	return nil
}

// Flush returns the immutable indexed world for post-commit publication only.
func (b *CommandBatch) Flush(ctx context.Context) (*stateparts.World, error) {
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
		if body == nil {
			return nil, fmt.Errorf("missing encoded batched world")
		}
		if err := writeChangedParts(ctx, b.tx, b.base, *p, body, writeStatePatchQuery); err != nil {
			return nil, err
		}
		return body, nil
	}
	return nil, ctx.Err()
}

const writeStatePatchQuery = `WITH advanced AS (UPDATE world_turn_heads SET batch_base_revision=$4,` + patchRevisionAndParts
const writeSinglePatchQuery = `WITH advanced AS (UPDATE world_turn_heads SET ` + patchRevisionAndParts
const patchRevisionAndParts = `revision=$5,last_event_sequence=$2,updated_at=NOW() WHERE game_id=$3 AND state_schema_version=1 AND revision=$4 AND last_event_sequence=$6 RETURNING game_id) SELECT public.gameplay_apply_archive_parts(game_id,$1::jsonb) FROM advanced`

func writeChangedParts(ctx context.Context, tx *sqlx.Tx, base, after Aggregate, body *stateparts.World, query string) error {
	old := base.published
	if old == nil {
		var err error
		old, err = stateparts.ReadWorld(base.CanonicalStateJSON)
		if err != nil {
			return err
		}
	}
	payload, err := old.PatchJSON(body)
	if err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, query, payload, after.LastEventSequence, after.GameID, base.Revision, after.Revision, base.LastEventSequence)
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
