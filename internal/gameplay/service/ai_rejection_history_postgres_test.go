package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func TestActualRejectedBodiesJSONBHistorySurvivesEvictionAndForeignInterleaving(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for actual failed-body JSONB/owner history")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err = db.ExecContext(ctx, `CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`); err != nil {
		t.Fatal(err)
	}
	state := replacementQueryState(t)
	state.Phase.Mode = "simultaneous"
	state.Cities[0].Queue = state.Cities[0].Queue[:1]
	state, err = engine.WithQueueIdentities(state)
	if err != nil {
		t.Fatal(err)
	}
	old := state.Cities[0].Queue[0].EntryID
	sources := engine.Sources{Clock: fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	apply := func(id, actor, kind string, payload json.RawMessage) []engine.Event {
		t.Helper()
		var events []engine.Event
		state, events, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: id, ActorPlayerID: actor, Type: kind, Payload: payload}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		return events
	}
	apply("replace-original", "account-7", engine.CommandEditProduction, []byte(`{"city_id":"own-city","entries":[{"item_id":"candidate"}]}`))
	for n := 0; n < engine.NotificationWindow+1; n++ {
		payload, _ := json.Marshal(engine.EditProductionPayload{CityID: "own-city", Entries: []engine.QueueSelection{{EntryID: old}}})
		apply(fmt.Sprintf("actual-failure-%03d", n), "account-7", engine.CommandEditProduction, payload)
	}
	apply("finish-own", "account-7", engine.CommandRoundComplete, []byte(`{}`))
	events := apply("finish-other", "account-8", engine.CommandRoundComplete, []byte(`{}`))
	if len(events) != 1 || events[0].AIObservations == nil || len(events[0].AIObservations.Rejections) != 129 || len(state.Notifications) != 128 {
		t.Fatal("ordinary fixture did not evict a real result")
	}
	raw, _ := json.Marshal(events[0])
	if _, err = db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, state.EventSequence, state.Revision, string(raw)); err != nil {
		t.Fatal(err)
	}
	s := store.New(db)
	read := func(after int, limit int) store.AIObservationWindowRow {
		t.Helper()
		rows, err := s.AIRejectionWindow(ctx, 44, "account-7", state.EventSequence, state.EventSequence, state.EventSequence, after, limit)
		if err != nil || len(rows) != 1 {
			t.Fatal("actual failed-body owner query", err)
		}
		return rows[0]
	}
	scope := actorHistoryScope{GameID: 44, PlayerID: "account-7", RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, ThroughSequence: state.EventSequence, From: actorHistoryCursor{Sequence: state.EventSequence, ActorOrdinal: -1}}
	family := actorHistoryFamily[engine.AIRejectionObservation]{schema: engine.AIRejectionObservationVersion, admit: admitActorRejectionFact}
	row := read(-1, 128)
	facts, done, err := admitActorHistoryRow(row, scope, state.Phase.Turn, 128, family)
	if err != nil || !done || len(facts) != 129 || facts[0].Observation.Notification.CommandID != "actual-failure-000" || facts[128].Observation.Ordinal != 128 {
		t.Fatal("actual failed body/JSONB/strict owner admission lost evicted result", err)
	}
	original := append([]byte(nil), row.EntriesJSON...)
	if _, err = db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,rejections}','[{"ordinal":987,"player_id":"foreign","notification":{"command_id":"FOREIGN_FAILURE_CANARY"}}]'::jsonb || (payload_json->'ai_observations'->'rejections'))`); err != nil {
		t.Fatal(err)
	}
	changed := read(-1, 128)
	if !bytes.Equal(original, changed.EntriesJSON) || changed.ActorCount != 129 || bytes.Contains(changed.EntriesJSON, []byte("CANARY")) {
		t.Fatal("foreign rejection changed own ordinals/bytes/count")
	}
	row = read(127, 128)
	scope.From = actorHistoryCursor{Sequence: state.EventSequence, ActorOrdinal: 127}
	tail, done, err := admitActorHistoryRow(row, scope, state.Phase.Turn, 128, family)
	if err != nil || !done || len(tail) != 1 || tail[0].Observation.Notification.CommandID != "actual-failure-128" {
		t.Fatal("partial-parent continuation lost failure", err)
	}
}
