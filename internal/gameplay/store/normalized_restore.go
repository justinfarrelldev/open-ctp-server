package store

import (
	"context"
	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

const selectPhysicalRows = `SELECT section,member,manifest,payload::text FROM gameplay_state_parts WHERE game_id=$1`

// The caller holds the world token. Lock the current head and rules, then
// reconstruct the logical document from rows at that same commit. These are
// cold storage bytes: no typed snapshot or validation receipt is minted here.
func loadLockedWorld(ctx context.Context, tx *sqlx.Tx, gameID int64) (Aggregate, error) {
	fallback := func() (Aggregate, error) {
		return loadAggregate(contextualAggregateGetter{ctx: ctx, db: tx}, selectAggregateForUpdateQuery, gameID)
	}
	// Only PG jsonb::text has the container text format assembled here. Other
	// storage backends continue to provide their own canonical document.
	if tx.DriverName() != "postgres" {
		return fallback()
	}
	a := Aggregate{GameID: gameID}
	var hash, version *string
	err := tx.QueryRowxContext(ctx, selectPublishedHeaderQuery, gameID).Scan(&a.StateSchemaVersion, &a.Revision, &a.LastEventSequence, &a.Ruleset.CanonicalJSON, &hash, &version)
	if err != nil {
		return Aggregate{}, err
	}
	if a.StateSchemaVersion != StateSchemaV1 || hash == nil || version == nil {
		return fallback()
	}
	a.Ruleset.ContentHash, a.Ruleset.Version = *hash, *version
	d, eligible, err := readPhysicalRows(ctx, tx, gameID)
	if err != nil {
		return Aggregate{}, err
	}
	if !eligible {
		return fallback()
	}
	a.CanonicalStateJSON, err = stateparts.JoinPostgresRows(d)
	if err != nil {
		return fallback()
	}
	if err = ValidateAggregate(a); err != nil {
		return Aggregate{}, err
	}
	a.coldRows = true
	a.published, err = stateparts.ReadWorld(a.CanonicalStateJSON)
	return a, err
}
func readPhysicalRows(ctx context.Context, tx *sqlx.Tx, id int64) (stateparts.Document, bool, error) {
	r, err := tx.QueryxContext(ctx, selectPhysicalRows, id)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	d := stateparts.Document{}
	size := 0
	for r.Next() {
		var k stateparts.Key
		var v stateparts.Value
		var raw []byte
		if err = r.Scan(&k.Section, &k.Member, &v.Manifest, &raw); err != nil {
			return nil, false, err
		}
		size += len(raw) + len(k.Member) + len(k.Section)
		if size > 64<<20 || len(d) >= 1<<17 {
			return nil, false, r.Close()
		}
		v.JSON = raw
		d[k] = v
	}
	return d, true, r.Err()
}
