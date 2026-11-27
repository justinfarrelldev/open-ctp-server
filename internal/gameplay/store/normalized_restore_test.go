package store

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"regexp"
	"testing"
)

func TestColdPostgresPassReadsNormalizedRows(t *testing.T) {
	for _, malformed := range []bool{false, true} {
		db, m := newSQLMock(t)
		pg := sqlx.NewDb(db.DB, "postgres")
		a := fixtureAggregate()
		m.ExpectBegin()
		tx, err := pg.Beginx()
		if err != nil {
			t.Fatal(err)
		}
		m.ExpectQuery(regexp.QuoteMeta(lockWorldTokenQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow("t"))
		m.ExpectQuery(regexp.QuoteMeta(selectPublishedHeaderQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"schema", "revision", "sequence", "rules", "hash", "version"}).AddRow(1, 0, 0, `{}`, a.Ruleset.ContentHash, "fresh"))
		rows := sqlmock.NewRows([]string{"section", "member", "manifest", "payload"})
		if malformed {
			rows.AddRow("tiles", "", true, `["absent"]`)
		} else {
			rows.AddRow("tiles", "", true, `[]`)
		}
		m.ExpectQuery(`SELECT section,member,manifest,payload::text FROM gameplay_state_parts`).WithArgs(a.GameID).WillReturnRows(rows)
		if malformed {
			m.ExpectQuery(regexp.QuoteMeta(selectAggregateForUpdateQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"game_id", "state_schema_version", "revision", "last_event_sequence", "canonical_state_json", "ruleset_canonical_json", "ruleset_content_hash", "ruleset_version"}).AddRow(a.GameID, 1, 0, 0, `{"legacy":true}`, `{}`, a.Ruleset.ContentHash, "fresh"))
		}
		var p PublishedWorld
		got, e := p.LoadPassForUpdate(context.Background(), tx, a.GameID)
		if e != nil {
			t.Fatal(e)
		}
		want := `{"tiles": []}`
		if malformed {
			want = `{"legacy":true}`
		}
		if string(got.CanonicalStateJSON) != want || got.HasPublishedWorld() == malformed {
			t.Fatalf("malformed=%t got %s indexed %t", malformed, got.CanonicalStateJSON, got.HasPublishedWorld())
		}
		m.ExpectRollback()
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		if err := m.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
