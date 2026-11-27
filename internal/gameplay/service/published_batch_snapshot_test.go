package service

import (
	"bytes"
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func TestFinalEncoderPublishesOnlyFlushedSnapshot(t *testing.T) {
	var batch aiCommandBatch
	first := testState()
	s, err := engine.PrepareBatchStateSnapshot(first)
	if err != nil {
		t.Fatal(err)
	}
	_ = batch.publicationEncoder(s)
	first.Revision++
	s, err = engine.PrepareBatchStateSnapshot(first)
	if err != nil {
		t.Fatal(err)
	}
	encode := batch.publicationEncoder(s)
	if batch.publication != nil {
		t.Fatal("published speculative frontier")
	}
	world, err := encode()
	if err != nil {
		t.Fatal(err)
	}
	first.Players[0].ID = "factory mutation"
	got, err := batch.publication.Frontier().ReadOwned()
	if err != nil || got.Revision != first.Revision || got.Players[0].ID == "factory mutation" {
		t.Fatal("wrong final state", err)
	}
	raw, err := batch.publication.Frontier().CanonicalJSON()
	if err != nil || !bytes.Equal(raw, world.Bytes()) {
		t.Fatal("wrong publication bytes", err)
	}
}

func TestActorPublicationSharedWithHumanPass(t *testing.T) {
	svc, m := newMockService(t)
	actor := *svc
	s := testState()
	snap, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	world, typed, err := snap.PublicationWorld()
	if err != nil {
		t.Fatal(err)
	}
	a := store.Aggregate{GameID: 44, StateSchemaVersion: 1}
	actor.published.publish("locked", a, world, typed)
	for _, reader := range []*Service{svc, &actor} {
		m.ExpectBegin()
		tx, err := reader.store.BeginCommand()
		if err != nil {
			t.Fatal(err)
		}
		m.ExpectQuery("SELECT token::text FROM gameplay_world_tokens").WithArgs(44).WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow("locked"))
		m.ExpectQuery("SELECT h.state_schema_version").WithArgs(44).WillReturnRows(sqlmock.NewRows([]string{"schema", "revision", "sequence", "rules", "hash", "version"}).AddRow(1, 0, 0, `{}`, s.Rules.ContentHash, s.Rules.Version))
		load := reader.published.loadPassForUpdate
		if reader == &actor {
			load = reader.published.loadBatchForUpdate
		}
		a, frontier, err := load(context.Background(), tx, 44)
		if err != nil || frontier == nil || a.CanonicalStateJSON != nil {
			t.Fatal("no shared typed hit", err)
		}
		owned, err := frontier.ReadOwned()
		if err != nil || owned.Players[0].ID != "7" {
			t.Fatal("previous reader poisoned pass state", err)
		}
		owned.Players[0].ID = "changed"
		m.ExpectRollback()
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestActorPublicationSerializesGameWriters(t *testing.T) {
	svc, m := newMockService(t)
	s := testState()
	snap, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	world, typed, err := snap.PublicationWorld()
	if err != nil {
		t.Fatal(err)
	}
	s.Revision = 1
	second, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	nextWorld, nextTyped, err := second.PublicationWorld()
	if err != nil {
		t.Fatal(err)
	}
	// Hold the post-commit writer gate. Neither half of the next window may
	// be visible until both the handle and the typed candidate can be replaced.
	p := svc.published
	p.publish("old", store.Aggregate{GameID: 44, StateSchemaVersion: 1}, world, typed)
	p.publishMu.Lock()
	started, done := make(chan struct{}), make(chan struct{})
	go func() {
		close(started)
		p.publish("new", store.Aggregate{GameID: 42, StateSchemaVersion: 1, Revision: 1}, nextWorld, nextTyped)
		close(done)
	}()
	<-started
	select {
	case <-done:
		p.publishMu.Unlock()
		t.Fatal("writer bypassed publication gate")
	case <-time.After(20 * time.Millisecond):
	}
	check := func(id int64, token string, revision int64) {
		t.Helper()
		m.ExpectBegin()
		tx, err := svc.store.BeginCommand()
		if err != nil {
			t.Fatal(err)
		}
		m.ExpectQuery("SELECT token::text FROM gameplay_world_tokens").WithArgs(id).WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow(token))
		m.ExpectQuery("SELECT h.state_schema_version").WithArgs(id).WillReturnRows(sqlmock.NewRows([]string{"schema", "revision", "sequence", "rules", "hash", "version"}).AddRow(1, revision, 0, `{}`, s.Rules.ContentHash, s.Rules.Version))
		_, hit, err := p.loadBatchForUpdate(context.Background(), tx, id)
		if err != nil || hit == nil {
			t.Fatal("writer left mismatched publication", err)
		}
		owned, err := hit.ReadOwned()
		if err != nil || owned.Revision != revision {
			t.Fatal("typed hit belongs to other writer", err)
		}
		m.ExpectRollback()
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
	}
	func() {
		defer p.publishMu.Unlock()
		check(44, "old", 0)
	}()
	<-done
	check(42, "new", 1)

	// The superseded game cannot retain either half of its window. A cold
	// pass does not even consult the publication token for an unrelated game.
	m.ExpectBegin()
	tx, err := svc.store.BeginCommand()
	if err != nil {
		t.Fatal(err)
	}
	m.ExpectQuery(regexp.QuoteMeta(aggregateForUpdateQuery)).WithArgs(int64(44)).WillReturnRows(aggregateRows(t, testState()))
	a, hit, err := p.loadPassForUpdate(context.Background(), tx, 44)
	if err != nil || hit != nil || len(a.CanonicalStateJSON) == 0 {
		t.Fatal("expected displaced game to load cold", err)
	}
	m.ExpectRollback()
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
