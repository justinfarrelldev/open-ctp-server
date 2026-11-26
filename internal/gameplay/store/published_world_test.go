package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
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
	world, _ := stateparts.ReadWorld(a.CanonicalStateJSON)
	w.Publish("first", a.GameID, world)
	a.CanonicalStateJSON[0] = '!'
	for _, token := range []string{"first", "first", "second"} {
		m.ExpectQuery(regexp.QuoteMeta(lockWorldTokenQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow(token))
		world := `{"changed":true}`

		if token == "first" {
			m.ExpectQuery(regexp.QuoteMeta(selectPublishedHeaderQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"schema", "revision", "sequence", "rules", "hash", "version"}).AddRow(1, 0, 0, `{"fresh":true}`, a.Ruleset.ContentHash, "fresh"))
		} else {
			m.ExpectQuery(regexp.QuoteMeta(selectAggregateForUpdateQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"game_id", "state_schema_version", "revision", "last_event_sequence", "canonical_state_json", "ruleset_canonical_json", "ruleset_content_hash", "ruleset_version"}).AddRow(a.GameID, 1, 0, 0, world, `{"fresh":true}`, a.Ruleset.ContentHash, "fresh"))
		}
		got, err := w.LoadPassForUpdate(context.Background(), tx, a.GameID)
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

func TestColdPassDoesNotLockUnrelatedWorldToken(t *testing.T) {
	db, m := newSQLMock(t)
	m.ExpectBegin()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var w PublishedWorld
	a := fixtureAggregate()
	world, err := stateparts.ReadWorld(a.CanonicalStateJSON)
	if err != nil {
		t.Fatal(err)
	}
	w.Publish("irrelevant", a.GameID+1, world)
	m.ExpectQuery(regexp.QuoteMeta(selectAggregateForUpdateQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"game_id", "state_schema_version", "revision", "last_event_sequence", "canonical_state_json", "ruleset_canonical_json", "ruleset_content_hash", "ruleset_version"}).AddRow(a.GameID, 1, 0, 0, a.CanonicalStateJSON, a.Ruleset.CanonicalJSON, a.Ruleset.ContentHash, a.Ruleset.Version))
	if _, err := w.LoadPassForUpdate(context.Background(), tx, a.GameID); err != nil {
		t.Fatal(err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPublishedWorldEmptyFrontierDropsCachedWorld(t *testing.T) {
	var w PublishedWorld
	world, err := stateparts.ReadWorld([]byte(`{"old":true}`))
	if err != nil {
		t.Fatal(err)
	}
	w.Publish("old", 1, world)
	w.Publish("next", 1, nil)
	if w.canonical != nil {
		t.Fatal("retained stale world")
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
	world, _ := stateparts.ReadWorld(a.CanonicalStateJSON)
	w.Publish("deleted", a.GameID, world)
	m.ExpectQuery(regexp.QuoteMeta(lockWorldTokenQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"token"}))
	if _, err := w.LoadForUpdate(context.Background(), tx, a.GameID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing guard returned %v", err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBatchPublicationRequiresExactLockedHead(t *testing.T) {
	db, m := newSQLMock(t)
	m.ExpectBegin()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	a := fixtureAggregate()
	world, _ := stateparts.ReadWorld(a.CanonicalStateJSON)
	var w PublishedWorld
	pub := w.PublishBatch("generation", a, world)
	for _, test := range []struct {
		rev, seq int64
		hit      bool
	}{{a.Revision, a.LastEventSequence, true}, {a.Revision + 1, a.LastEventSequence, false}, {a.Revision, a.LastEventSequence + 1, false}} {
		m.ExpectQuery(regexp.QuoteMeta(lockWorldTokenQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow("generation"))
		m.ExpectQuery(regexp.QuoteMeta(selectPublishedHeaderQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"schema", "revision", "sequence", "rules", "hash", "version"}).AddRow(1, test.rev, test.seq, a.Ruleset.CanonicalJSON, a.Ruleset.ContentHash, a.Ruleset.Version))
		got, hit, err := w.LoadBatchForUpdate(context.Background(), tx, a.GameID, pub)
		if err != nil || hit != test.hit || (got.CanonicalStateJSON == nil) != hit {
			t.Fatalf("head %v: hit=%v err=%v", test, hit, err)
		}
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReplacedBatchPublicationCannotAuthorizeSameHead(t *testing.T) {
	db, m := newSQLMock(t)
	m.ExpectBegin()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	a := fixtureAggregate()
	first, _ := stateparts.ReadWorld(a.CanonicalStateJSON)
	second, _ := stateparts.ReadWorld([]byte(`{"fork":true}`))
	var w PublishedWorld
	stale := w.PublishBatch("first", a, first)
	w.PublishBatch("new", a, second)
	m.ExpectQuery(regexp.QuoteMeta(lockWorldTokenQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow("new"))
	m.ExpectQuery(regexp.QuoteMeta(selectPublishedHeaderQuery)).WithArgs(a.GameID).WillReturnRows(sqlmock.NewRows([]string{"schema", "revision", "sequence", "rules", "hash", "version"}).AddRow(1, a.Revision, a.LastEventSequence, a.Ruleset.CanonicalJSON, a.Ruleset.ContentHash, a.Ruleset.Version))
	got, hit, err := w.LoadBatchForUpdate(context.Background(), tx, a.GameID, stale)
	if err != nil || hit || string(got.CanonicalStateJSON) != `{"fork":true}` {
		t.Fatalf("same-head fork admitted: hit=%v err=%v", hit, err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
