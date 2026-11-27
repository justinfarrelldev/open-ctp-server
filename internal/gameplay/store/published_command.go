package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

// ColdRowRestore reports a fresh normalized read, as opposed to a token hit.
func (a Aggregate) ColdRowRestore() bool { return a.coldRows }

// HasPublishedWorld reports an indexed world bound to the locked base.
func (a Aggregate) HasPublishedWorld() bool { return a.published != nil }

// PersistPublishedCommand writes a single admitted successor from the same
// locked transaction. Unlike an AI batch it advances the world before storing
// evidence. The caller rolls back on any error and publishes only after commit.
func PersistPublishedCommand(ctx context.Context, tx *sqlx.Tx, base, after Aggregate, body *stateparts.World, r CommandReceipt, events []Event) error {
	if !base.HasPublishedWorld() || tx == nil || body == nil || after.CanonicalStateJSON != nil || base.GameID != after.GameID {
		return errors.New("missing locked base or indexed command successor")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateAggregateHeader(after); err != nil {
		return err
	}
	if err := validateAggregateRuleset(after.Ruleset); err != nil {
		return err
	}
	if err := validateCommandHistory(base.Revision, after, r, events, nil); err != nil {
		return err
	}
	if after.LastEventSequence-int64(len(events)) != base.LastEventSequence {
		return fmt.Errorf("command events must continue from sequence %d", base.LastEventSequence)
	}
	if err := writeChangedParts(ctx, tx, base, after, body, writeSinglePatchQuery); err != nil {
		return err
	}
	return writeCommandHistory(ctx, tx, r, events, nil)
}
