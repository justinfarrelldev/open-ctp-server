package service

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// Actual TEMP-only PostgreSQL command gateway, not mocked success or a second
// canonical read. This proves the source hook is installed by ExecuteAICommand,
// cursor/work/body share the original transaction, and receipt replay exits first.
func TestNativeParticipantProgressActualTEMPPostgresCASRollbackRestartAndReceipt(t *testing.T) {
	state, program := nativeLockedSourceFixture(t)
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("select TEMP-only PostgreSQL connection")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	for _, query := range []string{
		`CREATE TEMP TABLE games(id BIGINT PRIMARY KEY,status TEXT,owner_account_id BIGINT,updated_at TIMESTAMPTZ)`,
		`CREATE TEMP TABLE game_players(id BIGINT PRIMARY KEY,game_id BIGINT,account_id BIGINT,controller_kind TEXT)`,
		`CREATE TEMP TABLE world_snapshots(game_id BIGINT PRIMARY KEY,ruleset_canonical_json JSONB,ruleset_content_hash TEXT,ruleset_version TEXT)`,
		`CREATE TEMP TABLE world_turn_states(game_id BIGINT PRIMARY KEY,state_schema_version INT,revision BIGINT,last_event_sequence BIGINT,canonical_state_json JSONB,updated_at TIMESTAMPTZ)`,
		`CREATE TEMP TABLE gameplay_command_receipts(game_id BIGINT,actor_player_id BIGINT,idempotency_key TEXT,payload_sha256 TEXT,result_json JSONB,resulting_revision BIGINT,resulting_event_sequence BIGINT,PRIMARY KEY(game_id,actor_player_id,idempotency_key))`,
		`CREATE TEMP TABLE gameplay_events(game_id BIGINT,sequence BIGINT,revision BIGINT,ordinal INT,event_id TEXT,event_type TEXT,payload_json JSONB,PRIMARY KEY(game_id,sequence))`,
		`CREATE TEMP TABLE gameplay_event_outbox(game_id BIGINT,sequence BIGINT)`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{`INSERT INTO games VALUES(771,'started',NULL,NOW())`, `INSERT INTO game_players VALUES(7,771,7,'ai')`} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO world_snapshots VALUES(771,$1::jsonb,$2,$3)`, string(state.Rules.Definitions), state.Rules.ContentHash, state.Rules.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO world_turn_states VALUES(771,1,0,0,$1::jsonb,NOW())`, string(raw)); err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	sources.PrepareNativeParticipantProgress = func(engine.State, engine.NativeParticipantProgressRequest) (*engine.NativeParticipantProgressAdmission, error) {
		t.Fatal("ExecuteAICommand did not override configured source callback")
		return nil, nil
	}
	svc := New(store.New(db), sources)
	baseline, err := store.New(db).ReadAggregate(771)
	if err != nil {
		t.Fatal(err)
	}
	baselineState, err := engine.DecodeCanonicalStateJSON(baseline.CanonicalStateJSON)
	if err != nil {
		t.Fatal(err)
	}
	originalHash, err := engine.GameplayArtifactHash(state, nil)
	if err != nil {
		t.Fatal(err)
	}
	baselineHash, err := engine.GameplayArtifactHash(baselineState, nil)
	if err != nil || baselineHash != originalHash {
		t.Fatal("actual initial JSONB changed native artifact hash", originalHash, baselineHash, err)
	}
	input, err := NewAIGateway(svc).ControllerInput(context.Background(), 771, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	step, err := ai.PlanNativeParticipant(context.Background(), input, program)
	if err != nil || step.Command == nil {
		t.Fatal(step, err)
	}
	request := CommandRequest{GameID: 771, ExpectedRevision: 0, IdempotencyKey: step.CommandID, CommandID: step.CommandID, Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}
	// Source-semantic rejection of otherwise mechanically legal7 writes NOTHING.
	forged := request
	forged.Payload = []byte(`{"public_works_percent":7}`)
	if _, err := svc.ExecuteAICommand(context.Background(), "account-7", forged); err == nil {
		t.Fatal("caller policy substitution passed actual gateway")
	}
	if _, err := db.Exec(`ALTER TABLE pg_temp.gameplay_event_outbox ADD CONSTRAINT reject_native CHECK(sequence<0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ExecuteAICommand(context.Background(), "account-7", request); err == nil {
		t.Fatal("late outbox failure committed native body/cursor/work")
	}
	loaded, err := store.New(db).ReadAggregate(771)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(baseline.CanonicalStateJSON, loaded.CanonicalStateJSON) {
		t.Fatal("late failed native SQL differs from actual persisted DB baseline")
	}
	restored, err := engine.DecodeCanonicalStateJSON(loaded.CanonicalStateJSON)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := engine.CanonicalStateJSON(restored)
	if !bytes.Equal(raw, after) {
		for i := 0; i < len(raw) && i < len(after); i++ {
			if raw[i] != after[i] {
				t.Fatalf("rejected/late-failed actual SQL first byte difference at %d: original=%q restored=%q", i, raw[max(0, i-40):min(len(raw), i+100)], after[max(0, i-40):min(len(after), i+100)])
			}
		}
		t.Fatal("rejected/late-failed actual SQL changed original native authority/RNG", len(raw), len(after))
	}
	for _, table := range []string{"gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
		var count int
		if err := db.Get(&count, `SELECT count(*) FROM pg_temp.`+table); err != nil || count != 0 {
			t.Fatal("late transaction leaked artifacts", table, count, err)
		}
	}
	if _, err := db.Exec(`ALTER TABLE pg_temp.gameplay_event_outbox DROP CONSTRAINT reject_native`); err != nil {
		t.Fatal(err)
	}
	// The production Driver must consume the actor-private native input and
	// submit the actual country proposal with its original work CAS. It must
	// NOT choose a heuristic science command then automatically close the year.
	gateway := NewAIGateway(svc)
	var autonomous []ai.Submission
	driver := ai.NewDriver(gateway, gateway, ai.Config{ActionBudget: 1, CloseoutAfterAction: true, Observe: func(s ai.Submission) { autonomous = append(autonomous, s) }})
	driven, err := driver.Drive(context.Background(), 771, "account-7", 0)
	if err != nil || driven.Commands != 1 || driven.Revision != 1 || len(autonomous) != 1 || autonomous[0].AI == nil || autonomous[0].Type != request.Type || autonomous[0].CommandID != request.CommandID || !bytes.Equal(autonomous[0].Payload, request.Payload) {
		t.Fatal("actual native Driver/source/CAS/factory/body failed", driven, err, autonomous)
	}
	// A separately reconstructed authority must replay that SAME command.
	result, err := New(store.New(db), sources).ExecuteAICommand(context.Background(), "account-7", request)
	if err != nil || result.Revision != 1 {
		t.Fatal("actual source Driver receipt replay failed", result, err)
	}
	loaded, err = store.New(db).ReadAggregate(771)
	if err != nil {
		t.Fatal(err)
	}
	restored, err = engine.DecodeCanonicalStateJSON(loaded.CanonicalStateJSON)
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := engine.OwnNativeParticipantCursor(restored, "account-7")
	if err != nil || cursor.Phase != engine.NativeParticipantPhaseScience || cursor.Pending != nil || len(restored.AIControl.Players) != 1 || restored.AIControl.Players[0].Sequence != 1 || *restored.Nations[0].PublicWorksPercent != 30 || restored.RetailRNG.Calls != state.RetailRNG.Calls {
		t.Fatal("actual SQL restart lost exact source authority", cursor, err)
	}
	committedJSON, err := engine.CanonicalStateJSON(restored)
	if err != nil {
		t.Fatal(err)
	}
	var eventJSON []byte
	if err := db.Get(&eventJSON, `SELECT payload_json::text FROM pg_temp.gameplay_events WHERE sequence=1`); err != nil {
		t.Fatal(err)
	}
	var event engine.Event
	if err := json.Unmarshal(eventJSON, &event); err != nil {
		t.Fatal(err)
	}
	committedHash, err := engine.GameplayArtifactHash(restored, []engine.Event{event})
	if err != nil {
		t.Fatal(err)
	}
	for retry := 0; retry < 2; retry++ {
		replayed, err := svc.ExecuteAICommand(context.Background(), "account-7", request)
		if err != nil || replayed.Revision != 1 || replayed.ResultFormat != NativeGameplayResultVersion || !bytes.Equal(result.Receipt, replayed.Receipt) {
			t.Fatal("immutable source receipt replay changed", err)
		}
	}
	replayedAggregate, err := store.New(db).ReadAggregate(771)
	if err != nil {
		t.Fatal(err)
	}
	replayedState, err := engine.DecodeCanonicalStateJSON(replayedAggregate.CanonicalStateJSON)
	if err != nil {
		t.Fatal(err)
	}
	replayedJSON, err := engine.CanonicalStateJSON(replayedState)
	if err != nil || !bytes.Equal(committedJSON, replayedJSON) {
		t.Fatal("receipt replay changed actual canonical source state", err)
	}
	replayedHash, err := engine.GameplayArtifactHash(replayedState, []engine.Event{event})
	if err != nil || replayedHash != committedHash {
		t.Fatal("actual JSONB/replay changed source artifact/RNG/event identity", committedHash, replayedHash, err)
	}
	stale := request
	stale.IdempotencyKey = "different-receipt"
	stale.CommandID = "different-command"
	if _, err := svc.ExecuteAICommand(context.Background(), "account-7", stale); StatusCode(err) != 409 {
		t.Fatal("stale original source CAS accepted", err)
	}
	for _, table := range []string{"gameplay_command_receipts", "gameplay_events", "gameplay_event_outbox"} {
		var count int
		if err := db.Get(&count, `SELECT count(*) FROM pg_temp.`+table); err != nil || count != 1 {
			t.Fatal("source replay duplicated actual artifacts", table, count, err)
		}
	}
}
