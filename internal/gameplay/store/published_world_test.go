package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPublishedWorldRequiresLockedDatabaseToken(t *testing.T) {
	db, m := newSQLMock(t)
	m.ExpectBegin()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var w PublishedWorld
	a := fixtureAggregate()
	original := string(a.CanonicalStateJSON)
	w.Publish("first", a)
	a.CanonicalStateJSON[0] = '!'
	for _, token := range []string{"first", "first", "second"} {
		m.ExpectQuery(regexp.QuoteMeta(lockWorldTokenQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow(token))
		world := `{"changed":true}`

		if token == "first" {
			m.ExpectQuery(regexp.QuoteMeta(selectPublishedHeaderQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"schema", "revision", "sequence", "rules", "hash", "version"}).AddRow(1, 0, 0, `{"fresh":true}`, a.Ruleset.ContentHash, "fresh"))
		} else {
			m.ExpectQuery(regexp.QuoteMeta(selectAggregateForUpdateQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"game_id", "state_schema_version", "revision", "last_event_sequence", "canonical_state_json", "ruleset_canonical_json", "ruleset_content_hash", "ruleset_version"}).AddRow(a.GameID, 1, 0, 0, world, `{"fresh":true}`, a.Ruleset.ContentHash, "fresh"))
		}
		got, err := w.LoadForUpdate(context.Background(), tx, a.GameID)
		if err != nil {
			t.Fatal(err)
		}
		if token == "first" {
			world = original
		}
		if string(got.CanonicalStateJSON) != world || got.Ruleset.Version != "fresh" {
			t.Fatal(got)
		}
		got.CanonicalStateJSON[0] = '?'
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPublishedWorldMissingTokenFailsClosed(t *testing.T) {
	db, m := newSQLMock(t)
	m.ExpectBegin()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	a := fixtureAggregate()
	var w PublishedWorld
	w.Publish("deleted", a)
	m.ExpectQuery(regexp.QuoteMeta(lockWorldTokenQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"token"}))
	if _, err := w.LoadForUpdate(context.Background(), tx, a.GameID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing guard returned %v", err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
