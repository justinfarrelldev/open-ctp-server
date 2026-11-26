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
// mutate cached bytes. Admission always locks and reads the current header and rules pin.
type PublishedWorld struct {
	mu        sync.Mutex
	gameID    int64
	token     string
	canonical *stateparts.World
	batch     BatchPublication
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
	a, _, err := w.LoadBatchForUpdate(ctx, tx, gameID, BatchPublication{})
	return a, err
}

// BatchPublication identifies one specific post-commit publication (not just
// a revision). The opaque handle can be copied without exposing the expected
// head to callers. Its zero value never authorizes a typed read.
type BatchPublication struct{ head *batchPublicationHead }

func (p BatchPublication) Retained() bool { return p.head != nil }

type batchPublicationHead struct {
	schema             int
	revision, sequence int64
}

// LoadBatchForUpdate omits the canonical byte copy only for the exact
// candidate under token and head locks. Rules pins always come from the DB.
func (w *PublishedWorld) LoadBatchForUpdate(ctx context.Context, tx *sqlx.Tx, gameID int64, candidate BatchPublication) (Aggregate, bool, error) {
	token, err := LockedWorldToken(ctx, tx, gameID)
	if err != nil {
		return Aggregate{}, false, err
	}
	w.mu.Lock()
	var canonical *stateparts.World
	matched := candidate.Retained() && candidate == w.batch
	if gameID == w.gameID && token == w.token {
		canonical = w.canonical
	}
	w.mu.Unlock()
	if canonical == nil {
		a, err := loadAggregate(contextualAggregateGetter{ctx: ctx, db: tx}, selectAggregateForUpdateQuery, gameID)
		return a, false, err
	}
	a := Aggregate{GameID: gameID, published: canonical}
	err = tx.QueryRowxContext(ctx, selectPublishedHeaderQuery, gameID).Scan(&a.StateSchemaVersion, &a.Revision, &a.LastEventSequence, &a.Ruleset.CanonicalJSON, &a.Ruleset.ContentHash, &a.Ruleset.Version)
	if err != nil {
		return Aggregate{}, false, err
	}
	if matched && a.StateSchemaVersion == candidate.head.schema && a.Revision == candidate.head.revision && a.LastEventSequence == candidate.head.sequence {
		if err := validateAggregateHeader(a); err != nil {
			return Aggregate{}, false, err
		}
		if err := validateAggregateRuleset(a.Ruleset); err != nil {
			return Aggregate{}, false, err
		}
		return a, true, nil
	}
	a.CanonicalStateJSON = canonical.Bytes()
	if err := ValidateAggregate(a); err != nil {
		return Aggregate{}, false, err
	}
	return a, false, nil
}

// Publish only after a successful commit, using the token read after Flush.
func (w *PublishedWorld) Publish(token string, gameID int64, world *stateparts.World) {
	w.publish(token, gameID, world, BatchPublication{})
}

func (w *PublishedWorld) PublishBatch(token string, a Aggregate, world *stateparts.World) BatchPublication {
	return w.publish(token, a.GameID, world, BatchPublication{&batchPublicationHead{a.StateSchemaVersion, a.Revision, a.LastEventSequence}})
}

func (w *PublishedWorld) publish(token string, gameID int64, world *stateparts.World, batch BatchPublication) BatchPublication {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.batch = BatchPublication{}
	w.gameID, w.token, w.canonical = gameID, token, nil
	if world != nil && world.Size() <= 64<<20 {
		owned := *world
		w.canonical = &owned
		w.batch = batch
	}
	return w.batch
}
