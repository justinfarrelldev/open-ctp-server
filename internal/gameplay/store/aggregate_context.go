package store

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
)

type contextualAggregateGetter struct {
	ctx context.Context
	db  *sqlx.DB
}

func (g contextualAggregateGetter) Get(destination any, query string, args ...any) error {
	return g.db.GetContext(g.ctx, destination, query, args...)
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
	aggregate, err := loadAggregate(contextualAggregateGetter{ctx: ctx, db: s.db}, selectAggregateQuery, gameID)
	if canceled := ctx.Err(); canceled != nil {
		return Aggregate{}, canceled
	}
	return aggregate, err
}
