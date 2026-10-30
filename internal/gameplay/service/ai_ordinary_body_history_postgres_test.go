package service

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

// Actual supported ordinary scalar bodies -> canonical event JSONB -> bounded
// actor-before-number SQL -> strict typed admission. This is database-boundary
// evidence, not independent original retail verification.
func TestOrdinaryBodyActualCommandsJSONBHistoryForeignNoninterference(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for isolated ordinary-body JSONB boundary acceptance")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`); err != nil {
		t.Fatal(err)
	}
	state := controllerInputState(t)
	state.AIControl.Players = nil
	state, err = engine.InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	state.Nations = []engine.Nation{{ID: state.Players[0].NationID}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ActorPlayerID: "account-7", Type: engine.CommandSetPublicWorksRate}
	sources := engine.Sources{Clock: fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	for _, body := range []struct{ id, payload string }{{"first", `{"public_works_percent":58}`}, {"second", `{"public_works_percent":37}`}} {
		command.ID = body.id
		command.Payload = []byte(body.payload)
		var events []engine.Event
		state, events, _, err = engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(events[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, state.EventSequence, state.Revision, string(raw)); err != nil {
			t.Fatal(err)
		}
		snapshot, err := engine.CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(snapshot)
		if err != nil {
			t.Fatal(err)
		}
	}
	s := store.New(db)
	rows, err := s.AIOrdinaryBodyWindow(ctx, 44, "account-7", 1, 2, 0, -1, 2)
	if err != nil || len(rows) != 2 {
		t.Fatalf("actual body SQL: %v rows%d", err, len(rows))
	}
	family := actorHistoryFamily[engine.AIOrdinaryBodyObservation]{schema: engine.AIOrdinaryBodyObservationVersion, admit: func(raw []byte, actor string, ordinal, turn int) (engine.AIOrdinaryBodyObservation, error) {
		return admitActorOrdinaryBodyFact(raw, actor, ordinal, turn)
	}}
	scope := actorHistoryScope{GameID: 44, PlayerID: "account-7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, ThroughSequence: 2, From: actorHistoryCursor{ActorOrdinal: -1}}
	for n, row := range rows {
		facts, done, err := admitActorHistoryRow(row, scope, state.Phase.Turn, 2, family)
		if err != nil || !done || len(facts) != 1 || facts[0].Observation.CommandID != []string{"first", "second"}[n] || facts[0].Observation.Ordinal != 0 {
			t.Fatalf("actual body admission=%+v done%v err%v", facts, done, err)
		}
	}
	original := append([]byte(nil), rows[0].EntriesJSON...)
	if _, err = db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,ordinary_bodies}','[{"ordinal":999,"player_id":"foreign","command_id":"FOREIGN_BODY_CANARY","body_payload":{"secret":"FOREIGN_SECRET_CANARY"}}]'::jsonb || (payload_json->'ai_observations'->'ordinary_bodies'))`); err != nil {
		t.Fatal(err)
	}
	rows, err = s.AIOrdinaryBodyWindow(ctx, 44, "account-7", 1, 2, 0, -1, 2)
	if err != nil || len(rows) != 2 || !bytes.Equal(original, rows[0].EntriesJSON) || rows[0].ActorCount != 1 || bytes.Contains(rows[0].EntriesJSON, []byte("CANARY")) {
		t.Fatal("foreign result changed actor bytes/count/order", err)
	}
	// Transaction failure cannot leave a fabricated accepted body in history.
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO gameplay_events SELECT game_id,3,3,payload_json FROM gameplay_events WHERE sequence=1`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.GetContext(ctx, &count, `SELECT count(*) FROM gameplay_events WHERE sequence=3`); err != nil || count != 0 {
		t.Fatal("failed transaction retained body", err)
	}
}
