package store

import (
	"context"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
	"testing"
)

func TestPublishedCommandRequiresLockedBaseAndCASBeforeReceipt(t *testing.T) {
	for _, mode := range []string{"cold", "stale", "success"} {
		t.Run(mode, func(t *testing.T) {
			db, m := newSQLMock(t)
			m.ExpectBegin()
			tx, err := db.Beginx()
			if err != nil {
				t.Fatal(err)
			}
			base := fixtureAggregate()
			body, err := stateparts.ReadWorld(base.CanonicalStateJSON)
			if err != nil {
				t.Fatal(err)
			}
			if mode != "cold" {
				base.published = body
			}
			after := base
			after.Revision++
			after.CanonicalStateJSON = nil
			r := CommandReceipt{GameID: base.GameID, ActorPlayerID: 7, IdempotencyKey: "p", PayloadSHA256: base.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: after.Revision}
			if mode != "cold" {
				n := int64(0)
				if mode == "success" {
					n = 1
				}
				// A single revision is admitted before its receipt. The batch marker
				// instead requires every receipt to exist before advancing.
				m.ExpectExec("WITH advanced AS \\(UPDATE world_turn_heads SET revision=").WithArgs([]byte(`{"set":[],"delete":[]}`), int64(0), base.GameID, int64(0), int64(1), int64(0)).WillReturnResult(sqlmock.NewResult(0, n))
			}
			if mode == "success" {
				m.ExpectExec("INSERT INTO gameplay_command_receipts").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			err = PersistPublishedCommand(context.Background(), tx, base, after, body, r, nil)
			if mode == "cold" && err == nil || mode == "stale" && !errors.Is(err, ErrStaleRevision) || mode == "success" && err != nil {
				t.Fatalf("%s: %v", mode, err)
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
