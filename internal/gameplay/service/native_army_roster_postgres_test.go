package service

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual ordinary singleton→group→ungroup→death through TEMP JSONB after EVERY
// body. The canonical Army.UnitIDs, not a second roster, holds each cohort.
func TestNativeArmyRosterActualPostgresCanonicalOrderRestart(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for TEMP-only source army restart")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE native_army_restart(body integer PRIMARY KEY,state jsonb)`); err != nil {
		t.Fatal(err)
	}
	s := nativeLifecycleServiceFixture(t, func(rt *rules.RuntimeRules) {
		rt.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
		rt.NativeTransitVersion = rules.NativeTransitVersion
	})
	sources := engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	initial, err := engine.SourceActorArmyRoster(s, "account-7")
	if err != nil || len(initial) != 2 {
		t.Fatal(initial, err)
	}
	for i, body := range []struct{ kind, payload string }{{engine.CommandArmyCreate, `{"army_id":"Z-source-group","unit_ids":["z","a"]}`}, {engine.CommandArmyLeave, `{"army_id":"Z-source-group","unit_id":"z"}`}, {engine.CommandDisband, `{"unit_id":"a"}`}} {
		next, _, _, err := engine.Apply(s, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: body.kind, ActorPlayerID: "account-7", Type: body.kind, Payload: []byte(body.payload)}, s.Rules, sources)
		if err != nil {
			t.Fatal(i, err)
		}
		expected, err := engine.SourceActorArmyRoster(next, "account-7")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO native_army_restart VALUES($1,$2::jsonb)`, i, string(raw)); err != nil {
			t.Fatal(err)
		}
		var jsonb []byte
		if err := db.QueryRowxContext(ctx, `SELECT state FROM native_army_restart WHERE body=$1`, i).Scan(&jsonb); err != nil {
			t.Fatal(err)
		}
		s, err = engine.DecodeCanonicalStateJSON(jsonb)
		if err != nil {
			t.Fatal(err)
		}
		for _, unit := range s.Units {
			inWormhole, err := engine.SourceUnitInWormhole(s, unit.ID)
			if err != nil || inWormhole {
				t.Fatal("actual birth flag lost through JSONB/body", unit.ID, inWormhole, err)
			}
		}
		actual, err := engine.SourceActorArmyRoster(s, "account-7")
		if err != nil || !reflect.DeepEqual(actual, expected) {
			t.Fatal("JSONB reordered semantic source armies", actual, expected, err)
		}
		replay, err := engine.CanonicalStateJSON(s)
		if err != nil {
			t.Fatal(err)
		}
		// JSONB legitimately reformats the opaque Rules.Definitions object.
		// Compare complete semantic authority and exact source arrays separately.
		canonicalBefore, err := rules.CanonicalDefinitions(raw)
		if err != nil {
			t.Fatal(err)
		}
		canonicalAfter, err := rules.CanonicalDefinitions(replay)
		if err != nil || !bytes.Equal(canonicalBefore, canonicalAfter) {
			t.Fatal("source army semantic canonical restart differs", err)
		}
	}
	final, err := engine.SourceActorArmyRoster(s, "account-7")
	if err != nil || len(final) != 1 || final[0] == initial[0] || final[0] == initial[1] {
		t.Fatal("actual final singleton reused old identity", final, err)
	}
	foreign, err := engine.SourceActorArmyRoster(s, "account-8")
	if err != nil || foreign == nil || len(foreign) != 0 {
		t.Fatal("foreign empty source roster borrowed own armies", foreign, err)
	}
}
