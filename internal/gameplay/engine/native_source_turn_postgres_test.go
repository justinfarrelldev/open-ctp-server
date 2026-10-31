package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	_ "github.com/lib/pq"
)

func nativeSourceTEMPDatabase(t *testing.T) *sqlx.DB {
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
	return db
}
func nativeSourceMovedState(t *testing.T) (State, State, []Event, Result) {
	t.Helper()
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	next, events, result, err := ApplyContext(context.Background(), state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-source-body", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	return state, next, events, result
}

// This is actual body/frame/storage compatibility, not an original-binary or
// full native turn oracle. Real shared movement executes at source year1; its
// physical frame is no longer reusable after the successful receipt frontier.
func TestNativeSourceActualBodyFrameJSONBRestartArtifactAndRNG(t *testing.T) {
	db := nativeSourceTEMPDatabase(t)
	_, next, events, _ := nativeSourceMovedState(t)
	canonical, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := GameplayArtifactHash(next, events)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TEMP TABLE native_source_artifacts(state JSONB,events JSONB)`); err != nil {
		t.Fatal(err)
	}
	eventJSON, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO native_source_artifacts VALUES($1::jsonb,$2::jsonb)`, string(canonical), string(eventJSON)); err != nil {
		t.Fatal(err)
	}
	var row struct {
		State  []byte `db:"state"`
		Events []byte `db:"events"`
	}
	if err := db.Get(&row, `SELECT state::text,events::text FROM native_source_artifacts`); err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(row.State)
	if err != nil {
		t.Fatal(err)
	}
	var persisted []Event
	if err := json.Unmarshal(row.Events, &persisted); err != nil {
		t.Fatal(err)
	}
	actual, err := GameplayArtifactHash(loaded, persisted)
	raw, encodeErr := CanonicalStateJSON(loaded)
	if err != nil || encodeErr != nil || actual != expected || !bytes.Equal(raw, canonical) || *loaded.RetailRNG != *next.RetailRNG || loaded.NativeSourceTurn.Generation != 2 || loaded.NativeSourceTurn.Stage != NativeSourceStagePhysicalResolution || loaded.NativeSourceTurn.Turn != 1 || loaded.Units[0].TileID != "t1" {
		t.Fatal("actual JSONB changed body/frame/RNG/artifact", expected, actual, err, encodeErr)
	}
	if _, err := CurrentNativeSourceExecutionFrame(loaded); err == nil {
		t.Fatal("past physical receipt frame became current execution permission")
	}
}
func TestNativeSourceActualFrameSQLCancellationCannotPublishCandidate(t *testing.T) {
	db := nativeSourceTEMPDatabase(t)
	before, next, events, result := nativeSourceMovedState(t)
	for _, query := range []string{
		`CREATE TEMP TABLE world_turn_states(game_id BIGINT,state_schema_version INT,revision BIGINT,last_event_sequence BIGINT,canonical_state_json JSONB,updated_at TIMESTAMPTZ)`,
		`CREATE TEMP TABLE gameplay_command_receipts(game_id BIGINT,actor_player_id BIGINT,idempotency_key TEXT,payload_sha256 TEXT,result_json JSONB,resulting_revision BIGINT,resulting_event_sequence BIGINT)`,
		`CREATE TEMP TABLE gameplay_events(game_id BIGINT,sequence BIGINT,revision BIGINT,ordinal INT,event_id TEXT,event_type TEXT,payload_json JSONB)`,
		`CREATE TEMP TABLE gameplay_event_outbox(game_id BIGINT,sequence BIGINT)`,
		`CREATE FUNCTION pg_temp.block_source_frame_outbox() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(10); RETURN NEW; END $$`,
		`CREATE TRIGGER block_source_frame_outbox BEFORE INSERT ON pg_temp.gameplay_event_outbox FOR EACH ROW EXECUTE FUNCTION pg_temp.block_source_frame_outbox()`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	original, err := CanonicalStateJSON(before)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO world_turn_states VALUES(771,1,0,0,$1::jsonb,NOW())`, string(original)); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	payload, err := json.Marshal(events[0])
	if err != nil {
		t.Fatal(err)
	}
	after := store.Aggregate{GameID: 771, StateSchemaVersion: 1, Revision: next.Revision, LastEventSequence: next.EventSequence, CanonicalStateJSON: canonical, Ruleset: store.RulesetPin{CanonicalJSON: next.Rules.Definitions, ContentHash: next.Rules.ContentHash, Version: next.Rules.Version}}
	receipt := store.CommandReceipt{GameID: 771, ActorPlayerID: 7, IdempotencyKey: "actual-source-body", PayloadSHA256: next.Rules.ContentHash, ResultJSON: []byte(`{}`), ResultingRevision: result.Revision, ResultingEventSequence: result.EventSequence}
	err = store.PersistCommandInTxContext(ctx, tx, 0, after, receipt, []store.Event{{GameID: 771, Sequence: events[0].Sequence, Revision: next.Revision, Ordinal: events[0].Ordinal, ID: events[0].ID, Type: events[0].Type, PayloadJSON: payload}})
	_ = tx.Rollback()
	if err == nil || ctx.Err() != context.DeadlineExceeded || !strings.Contains(err.Error(), "outbox") || !strings.Contains(strings.ToLower(err.Error()), "cancel") {
		t.Fatal("actual native frame SQL did not cancel", err, ctx.Err())
	}
	unchanged, err := CanonicalStateJSON(before)
	if err != nil || !bytes.Equal(original, unchanged) || before.NativeSourceTurn.Generation != 1 || before.Units[0].TileID != "t0" {
		t.Fatal("failed frame persistence mutated old authority", err)
	}
	var exists bool
	if err := db.Get(&exists, `SELECT to_regclass('pg_temp.world_turn_states') IS NOT NULL`); err != nil || exists {
		t.Fatal("canceled pq session retained TEMP candidate", exists, err)
	}
}
