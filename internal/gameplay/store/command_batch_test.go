package store

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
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
	encodes := 0
	final := []byte(`{"phase":"turn"}`)
	a.CanonicalStateJSON = nil
	for i := int64(1); i <= 2; i++ {
		a.Revision = i
		a.LastEventSequence = i
		if i == 2 {
			m.ExpectExec(regexp.QuoteMeta(advanceBatchRevisionQuery)).WithArgs(int64(1), a.GameID, int64(0)).WillReturnResult(sqlmock.NewResult(0, 1))
		}
		expect(insertReceiptQuery)
		expect(insertAIExplorationStepQuery)
		expect(insertEventQuery)
		expect(insertOutboxQuery)
		receipt := CommandReceipt{GameID: a.GameID, ActorPlayerID: 7, IdempotencyKey: "key", PayloadSHA256: a.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: i, ResultingEventSequence: i}
		ev := Event{GameID: a.GameID, Sequence: i, Revision: i, ID: "event", Type: "turn", PayloadJSON: []byte(`{}`)}
		if err := b.Append(context.Background(), i-1, a, func() ([]byte, error) {
			encodes++
			if i != 2 {
				t.Fatal("encoded intermediate world")
			}
			return final, nil
		}, receipt, []Event{ev}, AIExplorationStep{GameID: a.GameID, ActorPlayerID: 7, Sequence: i, CommandType: "move", DestinationTileID: "t0"}); err != nil {
			t.Fatal(err)
		}
	}
	m.ExpectExec("WITH advanced AS").WithArgs([]byte(`{"set":[{"section":"phase","member":"","payload":"turn","manifest":false}],"delete":[]}`), int64(2), a.GameID, int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	world, err := b.Flush(context.Background())
	if err != nil || string(world) != string(final) {
		t.Fatalf("publishable frontier %s, error %v", world, err)
	}
	if encodes != 1 {
		t.Fatalf("encoded %d worlds", encodes)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBatchFlushFailureRequiresRollback(t *testing.T) {
	for _, reason := range []string{"encode", "CAS"} {
		t.Run(reason, func(t *testing.T) {
			db, m := newSQLMock(t)
			m.ExpectBegin()
			tx, err := db.Beginx()
			if err != nil {
				t.Fatal(err)
			}
			a := fixtureAggregate()
			b := NewCommandBatch(tx, a)
			base := a.CanonicalStateJSON
			a.CanonicalStateJSON = nil
			a.Revision++
			receipt := CommandReceipt{GameID: a.GameID, ActorPlayerID: 7, IdempotencyKey: "k", PayloadSHA256: a.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: a.Revision, ResultingEventSequence: a.LastEventSequence}
			m.ExpectExec(regexp.QuoteMeta(insertReceiptQuery)).WillReturnResult(sqlmock.NewResult(0, 1))
			failure := errors.New("encode error")
			err = b.Append(context.Background(), a.Revision-1, a, func() ([]byte, error) {
				if reason == "encode" {
					return nil, failure
				}
				return base, nil
			}, receipt, nil)
			if err != nil {
				t.Fatal(err)
			}
			if reason == "CAS" {
				failure = ErrStaleRevision
				m.ExpectExec(regexp.QuoteMeta(writeStatePatchQuery)).WithArgs([]byte(`{"set":[],"delete":[]}`), a.LastEventSequence, a.GameID, a.Revision-1).WillReturnResult(sqlmock.NewResult(0, 0))
			}
			if world, err := b.Flush(context.Background()); world != nil || !errors.Is(err, failure) {
				t.Fatalf("flush = %v", err)
			}
			if world, err := b.Flush(context.Background()); world != nil || !errors.Is(err, ErrStaleRevision) {
				t.Fatal("failed batch reused")
			}
			m.ExpectRollback()
			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
