package service

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"os"
	"testing"
	"time"
)

func TestDiplomaticV2ActualRoundJSONBPostgresOwnerEpochAndRollback(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for actual V2 round/JSONB/SQL acceptance")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`); err != nil {
		t.Fatal(err)
	}
	state := controllerInputState(t)
	state.AIControl.Players = nil
	state, err = engine.InitializeDiplomaticHistoryV2(state)
	if err != nil {
		t.Fatal(err)
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "ordinary-round", ActorPlayerID: "account-7", Type: engine.CommandRoundComplete, Payload: json.RawMessage(`{}`)}
	next, events, _, err := engine.Apply(state, command, state.Rules, engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(events[0])
	if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,1,$1,$2::jsonb)`, next.Revision, string(raw)); err != nil {
		t.Fatal(err)
	}
	rows, err := store.New(db).AIDiplomaticWindow(ctx, 44, "account-7", 1, 1, 0, -1, 1)
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	scope := actorHistoryScope{GameID: 44, PlayerID: "account-7", RulesHash: next.Rules.ContentHash, CatalogHash: next.AIControl.CatalogHash, From: actorHistoryCursor{ActorOrdinal: -1}}
	family := actorHistoryFamily[engine.AIDiplomaticObservation]{schema: engine.AIDiplomaticObservationVersion2, admit: admitActorDiplomaticFactV2}
	facts, done, err := admitActorHistoryRow(rows[0], scope, next.Phase.Turn, 1, family)
	if err != nil || !done || len(facts) != 1 || facts[0].Observation.Kind != "turn-start" || facts[0].Observation.Turn != 2 {
		t.Fatal("real ordinary round->JSONB->own source epoch", facts, err)
	}
	original := append([]byte(nil), rows[0].EntriesJSON...)
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,diplomacy}','[{"ordinal":999,"player_id":"foreign","kind":"FOREIGN_EPOCH_CANARY"}]'::jsonb || (payload_json->'ai_observations'->'diplomacy'))`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	rows, err = store.New(db).AIDiplomaticWindow(ctx, 44, "account-7", 1, 1, 0, -1, 1)
	if err != nil || rows[0].ActorCount != 1 || !bytes.Equal(original, rows[0].EntriesJSON) || bytes.Contains(rows[0].EntriesJSON, []byte("CANARY")) {
		t.Fatal("hidden epoch facts changed own bytes/order", err)
	}
	tx, err = db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,2,2,$1::jsonb)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	rows, err = store.New(db).AIDiplomaticWindow(ctx, 44, "account-7", 2, 2, 1, -1, 1)
	if err != nil || len(rows) != 0 {
		t.Fatal("rolled-back actor history appeared", err)
	}
}

func TestDiplomaticV2ActualResponseJSONBRetainsPostBodyPacts(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("actual V2 response/PostgreSQL acceptance")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`); err != nil {
		t.Fatal(err)
	}
	s := controllerInputState(t)
	s.AIControl.Players = nil
	s, err = engine.InitializeDiplomaticHistoryV2(s)
	if err != nil {
		t.Fatal(err)
	}
	apply := func(actor, kind, body string) {
		t.Helper()
		c := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-pact-body", ActorPlayerID: actor, Type: kind, Payload: json.RawMessage(body)}
		next, events, _, err := engine.Apply(s, c, s.Rules, engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}})
		if err != nil {
			t.Fatal(err)
		}
		s = next
		raw, _ := json.Marshal(events[0])
		if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, events[0].Sequence, s.Revision, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	apply("account-7", engine.CommandEstablishContact, `{"target_player_id":"account-8"}`)
	apply("account-7", engine.CommandProposeAgreement, `{"proposal_id":"p","target_player_id":"account-8","kind":"peace"}`)
	apply("account-8", engine.CommandRespondAgreement, `{"proposal_id":"p","accept":true}`)
	rows, err := store.New(db).AIDiplomaticWindow(ctx, 44, "account-7", 3, 3, 2, -1, 1)
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	scope := actorHistoryScope{GameID: 44, PlayerID: "account-7", RulesHash: s.Rules.ContentHash, CatalogHash: s.AIControl.CatalogHash, From: actorHistoryCursor{Sequence: 2, ActorOrdinal: -1}}
	family := actorHistoryFamily[engine.AIDiplomaticObservation]{schema: engine.AIDiplomaticObservationVersion2, admit: admitActorDiplomaticFactV2}
	facts, done, err := admitActorHistoryRow(rows[0], scope, 1, 1, family)
	if err != nil || !done || len(facts) != 1 {
		t.Fatal(facts, err)
	}
	proof := facts[0].Observation.Evidence
	if proof == nil || !proof.Peace || proof.War || proof.Trade {
		t.Fatal("SQL dropped actual post-body pair", facts)
	}
}
