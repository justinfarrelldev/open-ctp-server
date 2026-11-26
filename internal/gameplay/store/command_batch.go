package store

import (
	"context"
	"fmt"
	"github.com/jmoiron/sqlx"
)

// Intermediate headers satisfy the per-revision database guard without
// rewriting the TOASTed world. They are never committed with stale JSON.
const advanceBatchRevisionQuery = `UPDATE world_turn_states SET revision=revision+1,last_event_sequence=$1 WHERE game_id=$2 AND state_schema_version=1 AND revision=$3`

// CommandBatch is confined to one transaction holding the game's locks. The
// caller must roll back on ANY error and Flush before committing. Receipts,
// event evidence and outbox rows are staged per command, so later commands
// in the same transaction can consult their real predecessors.
type CommandBatch struct {
	tx               *sqlx.Tx
	gameID, revision int64
	pending          *Aggregate
	closed           bool
}

func NewCommandBatch(tx *sqlx.Tx, gameID, revision int64) *CommandBatch {
	return &CommandBatch{tx: tx, gameID: gameID, revision: revision}
}
func (b *CommandBatch) Append(ctx context.Context, expected int64, after Aggregate, r CommandReceipt, events []Event, steps ...AIExplorationStep) (err error) {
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
	if err = validateCommandWrite(expected, after, r, events, steps); err != nil {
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
	b.revision = after.Revision
	return nil
}
func (b *CommandBatch) Flush(ctx context.Context) error {
	if b.closed {
		return ErrStaleRevision
	}
	b.closed = true
	if p := b.pending; p != nil {
		return writeWorld(ctx, b.tx, *p, p.Revision-1)
	}
	return ctx.Err()
}
