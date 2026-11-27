package service

import (
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func TestActorTransactionGameRow(t *testing.T) {
	svc, m := newMockService(t)
	m.ExpectBegin()
	tx, err := svc.store.BeginCommand()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	b := &aiCommandBatch{tx: tx, aggregate: store.Aggregate{GameID: 44}, game: lockedGame{ID: 44, Status: "started"}}
	m.ExpectExec(regexp.QuoteMeta(updateGameStatusQuery)).WithArgs("started", int64(44)).WillReturnResult(sqlmock.NewResult(0, 1))
	for range 4 {
		row, e := b.commandGame(tx, 44)
		if e != nil || row.ID != 44 || row.Status != "started" {
			t.Fatal(row, e)
		}
		if e = b.recordStarted(tx, 44); e != nil {
			t.Fatal(e)
		}
	}
	if _, err := b.commandGame(tx, 45); err == nil {
		t.Fatal("borrowed game row across games")
	}
	if err := b.recordStarted(nil, 44); err == nil {
		t.Fatal("borrowed status across transactions")
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
