package store

import (
	"context"
	"encoding/json"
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
	encodeWorld func() ([]byte, error)
	closed      bool
}

func NewCommandBatch(tx *sqlx.Tx, base Aggregate) *CommandBatch {
	return &CommandBatch{tx: tx, base: base}
}

// Append records evidence immediately. The caller supplies an admitted world
// encoder, not serialized world bytes, and keeps its frontier immutable.
func (b *CommandBatch) Append(ctx context.Context, expected int64, after Aggregate, encodeWorld func() ([]byte, error), r CommandReceipt, events []Event, steps ...AIExplorationStep) (err error) {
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
		if err := writeChangedParts(ctx, b.tx, b.base, *p); err != nil {
			return nil, err
		}
		return body, nil
	}
	return nil, ctx.Err()
}

const writeStatePatchQuery = `WITH advanced AS (UPDATE world_turn_heads SET batch_base_revision=$4,revision=$5,last_event_sequence=$2,updated_at=NOW() WHERE game_id=$3 AND state_schema_version=1 AND revision=$4 AND last_event_sequence=$6 RETURNING game_id) SELECT public.gameplay_apply_state_parts(game_id,$1::jsonb) FROM advanced`

func writeChangedParts(ctx context.Context, tx *sqlx.Tx, base, after Aggregate) error {
	before, err := stateparts.Split(base.CanonicalStateJSON)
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
	r, err := tx.ExecContext(ctx, writeStatePatchQuery, payload, after.LastEventSequence, after.GameID, base.Revision, after.Revision, base.LastEventSequence)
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
