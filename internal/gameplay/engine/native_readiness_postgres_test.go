package engine

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

func TestSourceReadinessActualCommandAndRawInterpolationSurvivePostgresJSONB(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEMP-only PostgreSQL DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "CREATE TEMP TABLE native_readiness_raw_checkpoint (payload jsonb NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	state, _ := nativeReadinessState(t)
	if err := InitializeNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	command := fixtureCommand()
	command.Type = CommandSetReadiness
	command.Payload = []byte(`{"readiness":"peace"}`)
	state, _, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	command.ID = "actual-alert"
	command.Payload = []byte(`{"readiness":"alert"}`)
	state, _, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	state.Phase.Turn = 2
	if err := BeginNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	before, err := SourceReadinessHPModifier(state, "player-a")
	if err != nil || before <= .51 || before >= .52 {
		t.Fatal("actualfractionalreadinessnotprepared", before, err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO native_readiness_raw_checkpoint(payload) VALUES($1::jsonb)", string(raw)); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := conn.QueryRowContext(ctx, "SELECT payload::text FROM native_readiness_raw_checkpoint").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	after, err := SourceReadinessHPModifier(loaded, "player-a")
	if err != nil || after != before {
		t.Fatal("actualJSONB rounded/recomputed retained rawcurrent", before, after, err)
	}
}
