package store

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPersistCommandInTxContextRejectsCancellationWithoutSQL(t *testing.T) {
	db, mock := newSQLMock(t)
	mock.ExpectBegin()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := PersistCommandInTxContext(ctx, tx, 0, Aggregate{}, CommandReceipt{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled persistence reached validation/SQL", err)
	}
	mock.ExpectRollback().WillReturnError(nil)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := PersistCommandInTxContext(nil, nil, 0, Aggregate{}, CommandReceipt{}, nil); err == nil {
		t.Fatal("nil transaction/context accepted")
	}
}

func TestPersistCommandInTxContextPreservesZeroRowCAS(t *testing.T) {
	db, mock := newSQLMock(t)
	mock.ExpectBegin()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	after := fixtureAggregate()
	after.Revision = 1
	receipt := CommandReceipt{GameID: after.GameID, ActorPlayerID: 7, IdempotencyKey: "ctx-key", PayloadSHA256: after.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: 1}
	mock.ExpectExec(regexp.QuoteMeta(updateAggregateQuery)).WithArgs(after.CanonicalStateJSON, after.LastEventSequence, after.GameID, int64(0)).WillReturnResult(sqlmock.NewResult(0, 0))
	if err := PersistCommandInTxContext(context.Background(), tx, 0, after, receipt, nil); !errors.Is(err, ErrStaleRevision) {
		t.Fatal("context wrapper lost revision CAS", err)
	}
	mock.ExpectRollback()
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
