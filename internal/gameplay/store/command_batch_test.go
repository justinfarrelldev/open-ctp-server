package store

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"regexp"
	"testing"
)

func TestBatchWritesOneWorldAndRetainsEveryCommand(t *testing.T) {
	db, m := newSQLMock(t)
	m.ExpectBegin()
	tx, e := db.Beginx()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	a := fixtureAggregate()
	b := NewCommandBatch(tx, a)
	expect := func(query string) { m.ExpectExec(regexp.QuoteMeta(query)).WillReturnResult(sqlmock.NewResult(0, 1)) }
	for i := int64(1); i <= 2; i++ {
		a.Revision = i
		a.LastEventSequence = i
		if i == 2 {
			expect(advanceBatchRevisionQuery)
		}
		expect(insertReceiptQuery)
		expect(insertEventQuery)
		expect(insertOutboxQuery)
		receipt := CommandReceipt{GameID: a.GameID, ActorPlayerID: 7, IdempotencyKey: "key", PayloadSHA256: a.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: i, ResultingEventSequence: i}
		ev := Event{GameID: a.GameID, Sequence: i, Revision: i, ID: "event", Type: "turn", PayloadJSON: []byte(`{}`)}
		if err := b.Append(context.Background(), i-1, a, receipt, []Event{ev}); err != nil {
			t.Fatal(err)
		}
	}
	m.ExpectExec("WITH advanced AS").WithArgs([]byte(`{"set":[],"delete":[]}`), int64(2), a.GameID, int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := b.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
