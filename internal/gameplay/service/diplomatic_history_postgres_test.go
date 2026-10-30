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

func TestDiplomaticHistoryActualOrdinaryJSONBPostgresOwnerTerms(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for actual diplomatic JSONB/owner SQL acceptance")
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
	state, err = engine.InitializeDiplomaticHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	for n, c := range []engine.Command{
		{ActorPlayerID: "account-7", Type: engine.CommandEstablishContact, Payload: json.RawMessage(`{"target_player_id":"account-8"}`)},
		{ActorPlayerID: "account-8", Type: engine.CommandProposeAgreement, Payload: json.RawMessage(`{"proposal_id":"actual-p","target_player_id":"account-7","kind":"trade"}`)},
		{ActorPlayerID: "account-7", Type: engine.CommandRespondAgreement, Payload: json.RawMessage(`{"proposal_id":"actual-p","accept":true}`)},
	} {
		c.SchemaVersion = engine.CommandSchemaV1
		c.ID = c.Type
		next, events, _, err := engine.Apply(state, c, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(events[0])
		if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, n+1, next.Revision, string(raw)); err != nil {
			t.Fatal(err)
		}
		state = next
	}
	rows, err := store.New(db).AIDiplomaticWindow(ctx, 44, "account-7", 1, 3, 0, -1, 128)
	if err != nil || len(rows) != 3 {
		t.Fatal("SQL window", err)
	}
	family := actorHistoryFamily[engine.AIDiplomaticObservation]{schema: engine.AIDiplomaticObservationVersion, admit: admitActorDiplomaticFact}
	scope := actorHistoryScope{GameID: 44, PlayerID: "account-7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, From: actorHistoryCursor{ActorOrdinal: -1}}
	for n, row := range rows {
		facts, done, err := admitActorHistoryRow(row, scope, 1, 128, family)
		if err != nil || !done || len(facts) != 1 || facts[0].Ordinal != 0 {
			t.Fatal("SQL strict owner admission", facts, err)
		}
		if n == 2 {
			f := facts[0].Observation
			if f.Kind != "responded" || !f.Accept || f.ProposalID != "actual-p" || f.FromPlayerID != "account-8" || f.ToPlayerID != "account-7" || f.Term != "trade" {
				t.Fatal("actual removed proposal terms lost", f)
			}
		}
	}
	original := append([]byte(nil), rows[2].EntriesJSON...)
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,diplomacy}','[{"ordinal":999,"player_id":"foreign","proposal_id":"FOREIGN_DIPLOMATIC_CANARY"}]'::jsonb || (payload_json->'ai_observations'->'diplomacy'))`); err != nil {
		t.Fatal(err)
	}
	rows, err = store.New(db).AIDiplomaticWindow(ctx, 44, "account-7", 3, 3, 0, -1, 1)
	if err != nil || len(rows) != 1 || rows[0].ActorCount != 1 || !bytes.Equal(original, rows[0].EntriesJSON) || bytes.Contains(rows[0].EntriesJSON, []byte("CANARY")) {
		t.Fatal("foreign diplomacy changed own actor bytes/count/order", err)
	}
}
