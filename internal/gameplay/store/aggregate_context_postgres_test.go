package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// Connection-local fixtures only: never create/modify an operator's tables.
// This proves driver cancellation of the exact aggregate query, not AI parity.
func TestReadAggregateContextPostgresCancelsDatabaseWait(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for disposable PostgreSQL")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	setup, cancelSetup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelSetup()
	_, err = db.ExecContext(setup, `CREATE TEMP VIEW world_turn_states AS SELECT 44::bigint AS game_id, 0::integer AS state_schema_version, 0::bigint AS revision, 0::bigint AS last_event_sequence, '{}'::jsonb AS canonical_state_json FROM pg_sleep(2);
 CREATE TEMP TABLE world_snapshots(game_id bigint, ruleset_canonical_json jsonb, ruleset_content_hash text, ruleset_version text);
 INSERT INTO world_snapshots(game_id) VALUES(44);`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = New(db).ReadAggregateContext(ctx, 44)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected canceled DB wait: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("DB ignored query context for %v", elapsed)
	}
}
