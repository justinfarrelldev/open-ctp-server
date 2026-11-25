package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

type aggregateContextReader interface {
	GetContext(context.Context, any, string, ...any) error
}

type contextualAggregateGetter struct {
	ctx context.Context
	db  aggregateContextReader
}

func (g contextualAggregateGetter) Get(destination any, query string, args ...any) error {
	return g.db.GetContext(g.ctx, destination, query, args...)
}

// BeginSnapshotRead binds membership and the aggregate to one read-only MVCC
// snapshot. It takes no command row locks and cannot persist gameplay artifacts.
func (s *Store) BeginSnapshotRead(ctx context.Context) (*sqlx.Tx, error) {
	if ctx == nil {
		return nil, errors.New("snapshot read requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("gameplay store requires a database")
	}
	return s.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
}

// ReadAggregateInSnapshot uses the caller's already authorized read snapshot.
func ReadAggregateInSnapshot(ctx context.Context, tx *sqlx.Tx, gameID int64) (Aggregate, error) {
	if ctx == nil || tx == nil {
		return Aggregate{}, errors.New("aggregate snapshot requires context/transaction")
	}
	if err := ctx.Err(); err != nil {
		return Aggregate{}, err
	}
	return readAggregateContext(ctx, tx, gameID)
}

// ReadAggregateContext preserves the exact aggregate admission/SQL contract of
// ReadAggregate while letting bounded worker reads cancel in the database too.
// It adds no writer or cache; command transactions still own all mutation.
func (s *Store) ReadAggregateContext(ctx context.Context, gameID int64) (Aggregate, error) {
	if ctx == nil {
		return Aggregate{}, errors.New("aggregate read requires context")
	}
	if err := ctx.Err(); err != nil {
		return Aggregate{}, err
	}
	if s == nil || s.db == nil {
		return Aggregate{}, errors.New("gameplay store requires a database")
	}
	return readAggregateContext(ctx, s.db, gameID)
}

func readAggregateContext(ctx context.Context, reader aggregateContextReader, gameID int64) (Aggregate, error) {
	aggregate, err := loadAggregate(contextualAggregateGetter{ctx: ctx, db: reader}, selectAggregateQuery, gameID)
	if canceled := ctx.Err(); canceled != nil {
		return Aggregate{}, canceled
	}
	return aggregate, err
}
