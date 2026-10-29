package store

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func TestAIObservationWindowPostgresActorProjectionAndContinuation(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for isolated PostgreSQL query acceptance")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	// Connection-local TEMP table shadows any real relation. This test never
	// updates a caller's persisted game or relies on original installation data.
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE gameplay_events (game_id bigint, sequence bigint, revision bigint, payload_json jsonb, PRIMARY KEY(game_id,sequence))`); err != nil {
		t.Fatal(err)
	}
	raw := `{"sequence":1,"ai_observations":{"schema":"own-v1","game_id":44,"rules_hash":"rules","catalog_hash":"catalog","cities":[{"ordinal":0,"player_id":"foreign","city_id":"FOREIGN_PRIVATE_CANARY"},{"ordinal":1,"player_id":"own","city_id":"first"},{"ordinal":2,"player_id":"foreign","city_id":"FOREIGN_PRIVATE_CANARY"},{"ordinal":3,"player_id":"own","city_id":"second"}]}}`
	if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,1,1,$1::jsonb),(45,1,1,$1::jsonb)`, raw); err != nil {
		t.Fatal(err)
	}
	store := New(db)
	rows, err := store.AIObservationWindow(ctx, 44, "own", 1, 1, 0, -1, 1)
	if err != nil || len(rows) != 1 || rows[0].ActorCount != 2 {
		t.Fatalf("actual PostgreSQL actor window=%+v %v", rows, err)
	}
	var entries []struct {
		ActorOrdinal int            `json:"actor_ordinal"`
		Observation  map[string]any `json:"observation"`
	}
	if err := json.Unmarshal(rows[0].EntriesJSON, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].ActorOrdinal != 0 || entries[1].ActorOrdinal != 1 || entries[0].Observation["city_id"] != "first" || entries[1].Observation["city_id"] != "second" || entries[0].Observation["ordinal"] != nil || bytes.Contains(rows[0].EntriesJSON, []byte("FOREIGN_PRIVATE_CANARY")) {
		t.Fatalf("actor projection leaked global ordinal/foreign facts: %s", rows[0].EntriesJSON)
	}
	original := append([]byte(nil), rows[0].EntriesJSON...)
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json = jsonb_set(payload_json,'{ai_observations,cities}','[{"ordinal":100,"player_id":"foreign","city_id":"ADDITIONAL_HIDDEN_CANARY"}]'::jsonb || (payload_json->'ai_observations'->'cities')) WHERE game_id=44`); err != nil {
		t.Fatal(err)
	}
	unchanged, err := store.AIObservationWindow(ctx, 44, "own", 1, 1, 0, -1, 1)
	if err != nil || !bytes.Equal(original, unchanged[0].EntriesJSON) {
		t.Fatal("hidden foreign city count/ordering changed actor-relative observation bytes")
	}
	rows, err = store.AIObservationWindow(ctx, 44, "own", 1, 1, 1, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rows[0].EntriesJSON, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ActorOrdinal != 1 || entries[0].Observation["city_id"] != "second" {
		t.Fatal("actual PostgreSQL partial-parent continuation skipped/repeated entry")
	}
	rows, err = store.AIObservationWindow(ctx, 44, "unrelated", 1, 1, 0, -1, 1)
	if err != nil || len(rows) != 1 || rows[0].ActorCount != 0 || string(rows[0].EntriesJSON) != "[]" {
		t.Fatal("foreign-only event returned actor facts")
	}
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,cities}','[{}]'::jsonb) WHERE game_id=44`); err != nil {
		t.Fatal(err)
	}
	rows, err = store.AIObservationWindow(ctx, 44, "own", 1, 1, 0, -1, 1)
	if err != nil || rows[0].RecipientsValid {
		t.Fatal("malformed recipient silently became a complete empty own history")
	}
}
