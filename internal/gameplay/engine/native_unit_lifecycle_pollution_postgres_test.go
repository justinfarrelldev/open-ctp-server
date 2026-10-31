package engine

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

func TestNativeEventPollutionActualSignedCallbackSurvivesPostgresJSONB(t *testing.T) {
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
	if _, err := conn.ExecContext(ctx, "CREATE TEMP TABLE native_event_pollution_checkpoint(payload jsonb NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	state, _ := nativeUnitLifecyclePollutionState(t)
	appendPhysicalUnit(t, &state, "launch-callback", "player-a", state.Tiles[0].ID, 0)
	state.Units[0].TypeID = "UNIT_WARRIOR"
	if err := ApplyNativeUnitLaunchPollution(ctx, &state, "launch-callback"); err != nil {
		t.Fatal(err)
	}
	if err := AdjustNativeEventPollution(ctx, &state, "player-a", -109); err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO native_event_pollution_checkpoint(payload) VALUES($1::jsonb)", string(raw)); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := conn.QueryRowContext(ctx, "SELECT payload::text FROM native_event_pollution_checkpoint").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Nations[0].NativeEconomy.Ecology.EventHistory[0] != -9 || loaded.Nations[1].NativeEconomy.Ecology.EventHistory[0] != 0 {
		t.Fatal("SQLrestartedactualsignedcallbackas0/foreignpollution")
	}
	if err := ApplyNativeUnitLaunchPollution(ctx, &loaded, "launch-callback"); err != nil {
		t.Fatal(err)
	}
	if loaded.Nations[0].NativeEconomy.Ecology.EventHistory[0] != 91 {
		t.Fatal("SQLlostactualrawLaunch100/presencecontract")
	}
}
