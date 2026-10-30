package engine

import (
	"context"
	"database/sql"
	"math"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestNativeEconomyActualCallbackFractionsSurvivePostgresJSONB(t *testing.T) {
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
	if _, err := conn.ExecContext(ctx, "CREATE TEMP TABLE native_economy_fraction_checkpoint (payload jsonb NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	state, runtime := nativeEconomyState(t)
	workday := -1
	state.Nations[0].Workday = &workday
	// Happy::CalcCityIndependentWorkday: level-1 minus expectation0, coef.25.
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	if state.Cities[0].NativeEconomy.Happiness != 74.75 || math.Abs(state.Cities[0].NativeEconomy.Crime-.1025) > 1e-12 {
		t.Fatal("actual source callback fraction fixture changed")
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO native_economy_fraction_checkpoint(payload) VALUES($1::jsonb)", string(raw)); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := conn.QueryRowContext(ctx, "SELECT payload::text FROM native_economy_fraction_checkpoint").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	cache := restored.Cities[0].NativeEconomy
	if cache == nil || cache.Happiness != 74.75 || cache.Crime != state.Cities[0].NativeEconomy.Crime {
		t.Fatal("JSONB restarted fractional native callback as rounded legacy state")
	}
}
