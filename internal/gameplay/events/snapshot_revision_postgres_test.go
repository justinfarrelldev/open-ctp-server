package events

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

func TestSnapshotRevisionPostgresReturnsNoCanonicalWorldOnUnchangedWake(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GAMEPLAY_POSTGRES_DSN"))
	if dsn == "" {
		t.Skip("select disposable PostgreSQL")
	}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		var err error
		dsn, err = pq.ParseURL(dsn)
		if err != nil {
			t.Fatal(err)
		}
	}
	dsn += " search_path=pg_temp"
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE world_turn_states(game_id bigint PRIMARY KEY,state_schema_version integer,revision bigint,last_event_sequence bigint,canonical_state_json jsonb)`); err != nil {
		t.Fatal(err)
	}
	// SQL transfer boundary only, not a complete engine/native-turn fixture.
	tiles := make([]map[string]any, 9800)
	for n := range tiles {
		tiles[n] = map[string]any{"id": strconv.Itoa(n), "x": n % 100, "y": n / 100}
	}
	world, err := json.Marshal(map[string]any{"private": "foreign-canary", "tiles": tiles})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_turn_states VALUES(9,1,7,30,$1::jsonb)`, string(world)); err != nil {
		t.Fatal(err)
	}
	var revision, cursor int64
	var raw []byte
	if err := db.QueryRowxContext(ctx, snapshotAfterRevisionQuery, int64(9), int64(7)).Scan(&revision, &cursor, &raw); err != nil {
		t.Fatal(err)
	}
	if revision != 7 || cursor != 30 || raw != nil {
		t.Fatal("unchanged query fetched world", revision, cursor, len(raw))
	}
	if _, err := db.ExecContext(ctx, `UPDATE world_turn_states SET revision=8 WHERE game_id=9`); err != nil {
		t.Fatal(err)
	}
	calls := 0
	previous := int64(7)
	items, current, err := NewStore(db).resyncRevision(ctx, Viewer{GameID: 9, PlayerID: 42}, ProjectorFuncs{Snapshot: func(_ Viewer, raw []byte) ([]byte, error) {
		calls++
		if len(raw) < 20000 {
			t.Fatal("changed world missing")
		}
		return []byte(`{"revision":8,"tiles":[]}`), nil
	}}, &previous)
	if err != nil || current != 8 || calls != 1 || len(items) != 1 || items[0].ID != 30 {
		t.Fatal("same-cursor changed revision lost snapshot", current, calls, items, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE world_turn_states SET canonical_state_json=jsonb_set(canonical_state_json,'{terminal}','{"ended":false}'::jsonb) WHERE game_id=9`); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowxContext(ctx, terminalMetadataQuery, int64(9)).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) > 100 || strings.Contains(string(raw), "world") {
		t.Fatal("active terminal check transferred world", len(raw))
	}
	for _, legacy := range []string{`null`, `[]`, `"invalid-root"`, `{"terminal":{"ended":"invalid"}}`, `{"Terminal":{"ended":true}}`, `{"Terminal":false,"terminal":{"ended":false}}`} {
		if _, err := db.ExecContext(ctx, `UPDATE world_turn_states SET canonical_state_json=$1::jsonb WHERE game_id=9`, legacy); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowxContext(ctx, terminalMetadataQuery, int64(9)).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var canonical []byte
		if err := db.QueryRowxContext(ctx, terminalStateQuery, int64(9)).Scan(&cursor, &canonical); err != nil {
			t.Fatal(err)
		}
		got, gotErr := terminalStateEnded(raw)
		want, wantErr := terminalStateEnded(canonical)
		if got != want || (gotErr == nil) != (wantErr == nil) {
			t.Fatal("metadata erased legacy alias/error semantics", legacy, string(raw), got, want, gotErr, wantErr)
		}
	}
}
