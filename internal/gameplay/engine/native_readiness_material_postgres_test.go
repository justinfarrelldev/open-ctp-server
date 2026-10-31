package engine

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

func TestNativeReadinessMaterialActualDeathAndFractionSurvivePostgresJSONB(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEMP-only PostgreSQL DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "CREATE TEMP TABLE native_material_checkpoint(payload jsonb NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	state := nativeKillState(t)
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	if err := SetNativeReadinessLevel(&state, "player-a", "peace", false); err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO native_material_checkpoint(payload) VALUES($1::jsonb)", string(raw)); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := conn.QueryRowContext(ctx, "SELECT payload::text FROM native_material_checkpoint").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Nations[0].NativeEconomy.Readiness.Material.Cost != 1.5 {
		t.Fatal("JSONB rounded or recomputed ledger")
	}
	if err := KillNativeUnit(ctx, &restored, "unit", NativeUnitDeathDisbanded, ""); err != nil {
		t.Fatal(err)
	}
	if restored.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 || restored.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 7 {
		t.Fatal("restored actual death failed shared ledger/pollution")
	}
}
