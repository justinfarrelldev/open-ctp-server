package world

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

// Reuse the existing exact SQL/argument builders without changing their legacy
// Execer API. This adapter binds ONLY the caller's original transaction/context.
type worldContextExecer struct {
	ctx context.Context
	tx  *sqlx.Tx
}

func (e worldContextExecer) Exec(query string, args ...any) (sql.Result, error) {
	return e.tx.ExecContext(e.ctx, query, args...)
}
