package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func contextPersistencePostgres(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("select TEMP-only PostgreSQL connection")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { db.Close() })
	for _, query := range []string{
		`CREATE TEMP TABLE account(id BIGINT PRIMARY KEY)`,
		`CREATE TEMP TABLE game_players(game_id BIGINT,account_id BIGINT)`,
		`CREATE TEMP TABLE world_snapshots(game_id BIGINT PRIMARY KEY)`,
		`CREATE TEMP TABLE world_turn_states(game_id BIGINT PRIMARY KEY,state_schema_version INT,revision BIGINT,last_event_sequence BIGINT,canonical_state_json JSONB,updated_at TIMESTAMPTZ)`,
		`CREATE TEMP TABLE gameplay_command_receipts(game_id BIGINT,actor_player_id BIGINT,idempotency_key TEXT,payload_sha256 TEXT,result_json JSONB,resulting_revision BIGINT,resulting_event_sequence BIGINT)`,
		`CREATE TEMP TABLE gameplay_events(game_id BIGINT,sequence BIGINT,revision BIGINT,ordinal INT,event_id TEXT,event_type TEXT,payload_json JSONB)`,
		`CREATE TEMP TABLE gameplay_event_outbox(game_id BIGINT,sequence BIGINT)`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func stageContextStartupRows(t *testing.T, db *sqlx.DB) *sqlx.Tx {
	t.Helper()
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	for _, query := range []string{
		`INSERT INTO account VALUES(7)`,
		`INSERT INTO game_players VALUES(44,7)`,
		`INSERT INTO world_snapshots VALUES(44)`,
		`INSERT INTO world_turn_states VALUES(44,1,0,0,'{}',NOW())`,
	} {
		if _, err := tx.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	return tx
}

func contextStartupArtifacts() (Aggregate, CommandReceipt, []Event) {
	after := fixtureAggregate()
	after.Revision = 1
	after.LastEventSequence = 1
	receipt := CommandReceipt{GameID: 44, ActorPlayerID: 7, IdempotencyKey: "ctx-start", PayloadSHA256: after.Ruleset.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: 1, ResultingEventSequence: 1}
	events := []Event{{GameID: 44, Sequence: 1, Revision: 1, Ordinal: 0, ID: "ctx-event", Type: "game-start", PayloadJSON: []byte(`{}`)}}
	return after, receipt, events
}

func TestPersistCommandInTxContextCancelsActuallyBlockedTEMPPostgresWrite(t *testing.T) {
	db := contextPersistencePostgres(t)
	if _, err := db.Exec(`CREATE FUNCTION pg_temp.block_context_outbox() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(10); RETURN NEW; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER block_context_outbox BEFORE INSERT ON pg_temp.gameplay_event_outbox FOR EACH ROW EXECUTE FUNCTION pg_temp.block_context_outbox()`); err != nil {
		t.Fatal(err)
	}
	var originalPID int
	if err := db.Get(&originalPID, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	tx := stageContextStartupRows(t, db)
	after, receipt, events := contextStartupArtifacts()
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := PersistCommandInTxContext(ctx, tx, 0, after, receipt, events)
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) || !strings.Contains(strings.ToLower(err.Error()), "cancel") || time.Since(start) > 3*time.Second {
		t.Fatal("actual blocked SQL did not cancel", err, ctx.Err(), time.Since(start))
	}
	// lib/pq deliberately closes a canceled connection. Its open transaction is
	// aborted by disconnect, and ALL connection-local TEMP artifacts disappear.
	// Do not pretend this driver permits a follow-up query in that old session.
	_ = tx.Rollback()
	var newPID int
	if err := db.Get(&newPID, `SELECT pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	if newPID == originalPID {
		t.Fatal("pq canceled connection unexpectedly reused")
	}
	for _, table := range []string{"account", "game_players", "world_snapshots", "world_turn_states", "gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
		var object sql.NullString
		if err := db.Get(&object, `SELECT to_regclass($1)::text`, "pg_temp."+table); err != nil {
			t.Fatal(err)
		}
		if object.Valid {
			t.Fatal("canceled startup TEMP transaction/session leaked", table)
		}
	}
}

func TestPersistCommandInTxContextLateSQLFailureRollsBackAllStartupRows(t *testing.T) {
	db := contextPersistencePostgres(t)
	if _, err := db.Exec(`ALTER TABLE pg_temp.gameplay_event_outbox ADD CONSTRAINT reject_context_outbox CHECK(sequence<0)`); err != nil {
		t.Fatal(err)
	}
	tx := stageContextStartupRows(t, db)
	after, receipt, events := contextStartupArtifacts()
	if err := PersistCommandInTxContext(context.Background(), tx, 0, after, receipt, events); err == nil {
		t.Fatal("late outbox constraint did not reject staged command")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"account", "game_players", "world_snapshots", "world_turn_states", "gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
		var rows int
		if err := db.Get(&rows, `SELECT count(*) FROM pg_temp.`+table); err != nil {
			t.Fatal(err)
		}
		if rows != 0 {
			t.Fatal("late failed startup leaked staged rows", table, rows)
		}
	}
}
