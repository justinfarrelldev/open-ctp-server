package store

import (
	"context"
	"sync"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

const lockWorldTokenQuery = `SELECT token::text FROM gameplay_world_tokens WHERE game_id=$1 FOR UPDATE`
const selectPublishedHeaderQuery = `SELECT h.state_schema_version,h.revision,h.last_event_sequence,s.ruleset_canonical_json::text,s.ruleset_content_hash,s.ruleset_version
 FROM world_turn_heads h JOIN world_snapshots s USING(game_id)
 WHERE h.game_id=$1 FOR UPDATE OF h FOR SHARE OF s`

// PublishedWorld owns one bounded committed document. Neither caller can
// mutate cached bytes. Never cache a rules pin or header.
type PublishedWorld struct {
	mu        sync.Mutex
	gameID    int64
	token     string
	canonical *stateparts.World
}

// LockedWorldToken must be read in the command transaction. Every mutation
// of normalized world parts changes this row in the same DB transaction.
func LockedWorldToken(ctx context.Context, tx *sqlx.Tx, gameID int64) (string, error) {
	var token string
	err := tx.GetContext(ctx, &token, lockWorldTokenQuery, gameID)
	return token, err
}

// LoadPassForUpdate can reuse a preceding participant's publication. The
// first lookup is only a performance hint. LoadForUpdate rechecks game and
// token under the DB lock even if a newer publication won the intervening race.
func (w *PublishedWorld) LoadPassForUpdate(ctx context.Context, tx *sqlx.Tx, gameID int64) (Aggregate, error) {
	w.mu.Lock()
	candidate := w.canonical != nil && w.gameID == gameID
	w.mu.Unlock()
	if !candidate {
		return LoadAggregateForUpdate(tx, gameID)
	}
	return w.LoadForUpdate(ctx, tx, gameID)
}

func (w *PublishedWorld) LoadForUpdate(ctx context.Context, tx *sqlx.Tx, gameID int64) (Aggregate, error) {
	token, err := LockedWorldToken(ctx, tx, gameID)
	if err != nil {
		return Aggregate{}, err
	}
	w.mu.Lock()
	var canonical *stateparts.World
	if gameID == w.gameID && token == w.token {
		canonical = w.canonical
	}
	w.mu.Unlock()
	if canonical == nil {
		return loadAggregate(contextualAggregateGetter{ctx: ctx, db: tx}, selectAggregateForUpdateQuery, gameID)
	}
	a := Aggregate{GameID: gameID, CanonicalStateJSON: canonical.Bytes(), published: canonical}
	err = tx.QueryRowxContext(ctx, selectPublishedHeaderQuery, gameID).Scan(&a.StateSchemaVersion, &a.Revision, &a.LastEventSequence, &a.Ruleset.CanonicalJSON, &a.Ruleset.ContentHash, &a.Ruleset.Version)
	if err != nil {
		return Aggregate{}, err
	}
	if err := ValidateAggregate(a); err != nil {
		return Aggregate{}, err
	}
	return a, nil
}

// Publish only after a successful commit, using the token read after Flush.
func (w *PublishedWorld) Publish(token string, gameID int64, world *stateparts.World) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.gameID, w.token, w.canonical = gameID, token, nil
	if world != nil && world.Size() <= 64<<20 {
		w.canonical = world
	}
}
