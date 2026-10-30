package ai_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	_ "github.com/lib/pq"
)

type evidenceIDs struct {
	base  engine.IDSource
	calls int
}

func (i *evidenceIDs) Next() string { i.calls++; return i.base.Next() }

type evidenceDatabase struct {
	db      *sqlx.DB
	gateway *service.AIGateway
	service *service.Service
	state   engine.State
	program *rules.OriginalAIProgram
	ids     *evidenceIDs
	sources engine.Sources
}

func newEvidenceDatabase(t *testing.T, mode string, configure ...func(*engine.State)) *evidenceDatabase {
	t.Helper()
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set disposable PG16 DSN; TEMP tables only")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`CREATE TEMP TABLE games(id bigint PRIMARY KEY,status text,owner_account_id bigint,updated_at timestamptz)`,
		`CREATE TEMP TABLE game_players(id bigint PRIMARY KEY,game_id bigint,account_id bigint,controller_kind text)`,
		`CREATE TEMP TABLE world_turn_states(game_id bigint PRIMARY KEY,state_schema_version int,revision bigint,last_event_sequence bigint,canonical_state_json jsonb,updated_at timestamptz)`,
		`CREATE TEMP TABLE world_snapshots(game_id bigint PRIMARY KEY,ruleset_canonical_json jsonb,ruleset_content_hash text,ruleset_version text)`,
		`CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,ordinal int,event_id text,event_type text,payload_json jsonb,PRIMARY KEY(game_id,sequence))`,
		`CREATE TEMP TABLE gameplay_command_receipts(game_id bigint,actor_player_id bigint,idempotency_key text,payload_sha256 text,result_json jsonb,resulting_revision bigint,resulting_event_sequence bigint,PRIMARY KEY(game_id,actor_player_id,idempotency_key))`,
		`CREATE TEMP TABLE gameplay_event_outbox(game_id bigint,sequence bigint)`,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	state, program, sources := ai.EvidenceGatewayTestFixture(t)
	state.Phase.Mode = mode
	for _, change := range configure {
		change(&state)
	}
	ids := &evidenceIDs{base: sources.IDs}
	sources.IDs = ids
	svc := service.New(store.New(db), sources)
	svc.ObserveCommand = nil
	fixture := &evidenceDatabase{db: db, gateway: service.NewAIGateway(svc), service: svc, state: state, program: program, ids: ids, sources: sources}
	if _, err := db.ExecContext(ctx, `INSERT INTO games VALUES(44,'started',7,NOW());INSERT INTO game_players VALUES(7,44,7,'ai'),(8,44,8,'ai')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3)`, string(state.Rules.Definitions), state.Rules.ContentHash, state.Rules.Version); err != nil {
		t.Fatal(err)
	}
	fixture.persist(t, state, nil)
	fixture.reload(t)
	return fixture
}
func (f *evidenceDatabase) persist(t *testing.T, state engine.State, events []engine.Event) {
	t.Helper()
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO world_turn_states VALUES(44,$1,$2,$3,$4::jsonb,NOW()) ON CONFLICT(game_id) DO UPDATE SET canonical_state_json=EXCLUDED.canonical_state_json,revision=EXCLUDED.revision,last_event_sequence=EXCLUDED.last_event_sequence`, state.SchemaVersion, state.Revision, state.EventSequence, string(raw)); err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		body, _ := json.Marshal(event)
		if _, err := f.db.Exec(`INSERT INTO gameplay_events VALUES(44,$1,$2,$3,$4,$5,$6::jsonb)`, event.Sequence, state.Revision, event.Ordinal, event.ID, event.Type, string(body)); err != nil {
			t.Fatal(err)
		}
	}
	f.state = state
}
func (f *evidenceDatabase) input(t *testing.T) ai.ControllerInput {
	t.Helper()
	in, err := f.gateway.ControllerInput(context.Background(), 44, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	return in
}
func (f *evidenceDatabase) reload(t *testing.T) {
	t.Helper()
	aggregate, err := store.New(f.db).ReadAggregate(44)
	if err != nil {
		t.Fatal(err)
	}
	f.state, err = engine.DecodeCanonicalStateJSON(aggregate.CanonicalStateJSON)
	if err != nil {
		t.Fatal(err)
	}
}
func (f *evidenceDatabase) submit(t *testing.T, id, kind string, payload []byte, work *engine.AIWorkTransition) service.Result {
	t.Helper()
	if len(payload) == 0 {
		payload = []byte(`{}`)
	}
	result, err := f.service.ExecuteAICommand(context.Background(), "account-7", service.CommandRequest{GameID: 44, ExpectedRevision: f.state.Revision, IdempotencyKey: id, CommandID: id, Type: kind, Payload: payload, AI: work})
	if err != nil {
		t.Fatal(id, err)
	}
	f.reload(t)
	return result
}
func (f *evidenceDatabase) recover(t *testing.T) ai.EarlyCadenceOutcome {
	t.Helper()
	in := f.input(t)
	scan, err := ai.BeginEarlyCadenceBodyRecovery(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	for !scan.Complete() {
		next, err := ai.ReadEarlyCadenceBodyRecovery(context.Background(), in, *scan, f.gateway, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		scan = &next
	}
	if scan.Outcome() == nil {
		t.Fatal("actual body not recovered")
	}
	return *scan.Outcome()
}
func (f *evidenceDatabase) reject(t *testing.T, id, kind string, payload []byte, work *engine.AIWorkTransition) {
	t.Helper()
	if len(payload) == 0 {
		payload = []byte(`{}`)
	}
	before, _ := engine.CanonicalStateJSON(f.state)
	ids := f.ids.calls
	count := func(query string) int {
		var n int
		if err := f.db.Get(&n, query); err != nil {
			t.Fatal(err)
		}
		return n
	}
	receipts := count(`SELECT count(*) FROM gameplay_command_receipts`)
	events := count(`SELECT count(*) FROM gameplay_events`)
	_, err := f.service.ExecuteAICommand(context.Background(), "account-7", service.CommandRequest{GameID: 44, ExpectedRevision: f.state.Revision, IdempotencyKey: id, CommandID: id, Type: kind, Payload: payload, AI: work})
	if err == nil {
		t.Fatal("forged/stale work accepted", id)
	}
	f.reload(t)
	after, _ := engine.CanonicalStateJSON(f.state)
	rc := count(`SELECT count(*) FROM gameplay_command_receipts`)
	ec := count(`SELECT count(*) FROM gameplay_events`)
	if !bytes.Equal(before, after) || rc != receipts || ec != events || f.ids.calls != ids {
		t.Fatalf("failed verifier/CAS mutated state/work/RNG/IDs/receipts: %s stateEqual=%v receipts=%d/%d events=%d/%d ids=%d/%d err=%v", id, bytes.Equal(before, after), rc, receipts, ec, events, f.ids.calls, ids, err)
	}
}

// Actual accepted government body -> JSONB -> exact parent verification INSIDE
// locked service command transaction. Later overwrite is not historical evidence;
// the original body still authenticates at its actual older revision and turn.
func TestEvidenceGatewayActualPostgresBodyOverwriteAndCAS(t *testing.T) {
	f := newEvidenceDatabase(t, "sequential")
	ctx := context.Background()
	in := f.input(t)
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	f.reject(t, "wrong-attached-token", issued.Command.Type, issued.Command.Payload, issued.Work)
	f.submit(t, issued.CommandID, issued.Command.Type, issued.Command.Payload, issued.Work)
	f.submit(t, "actual-later-overwrite", engine.CommandSetGovernment, []byte(`{"government_id":"FISCAL_G"}`), nil)
	proof := f.recover(t)
	if proof.Revision >= f.state.Revision {
		t.Fatal("proof relabelled to current frontier")
	}
	in = f.input(t)
	step, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Outcomes: []ai.EarlyCadenceOutcome{proof}})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"actor", "parent", "revision", "turn", "payload", "rejection", "old-frontier"} {
		t.Run(kind, func(t *testing.T) {
			bad := ai.EvidenceGatewayMutateTestWork(t, step.Work, func(m *ai.StrategicCheckpoint) {
				o := m.Completed[0].Outcome
				switch kind {
				case "actor":
					o.Identity.PlayerID = "account-8"
				case "parent":
					o.Sequence = f.state.EventSequence
				case "revision":
					o.Revision = f.state.Revision
				case "turn":
					o.Turn++
				case "payload":
					o.Body.Payload = []byte(`{"government_id":"FISCAL_G"}`)
				case "rejection":
					o.Body = nil
					o.Rejection = &ai.RejectionHistoryEntry{Revision: o.Revision, Sequence: o.Sequence, Observation: engine.AIRejectionObservation{CommandType: o.CommandType, PlayerID: "account-7", CommandPayload: []byte(`{"government_id":"NEXT_G"}`), Notification: engine.Notification{ID: "order-rejected:" + strings.Repeat("a", 64), PlayerID: "account-7", Kind: "order.rejected", Turn: o.Turn, CommandID: o.CommandID}}}
				case "old-frontier":
					o.Sequence = 0
				}
			})
			f.reject(t, step.CommandID, step.Command.Type, step.Command.Payload, bad)
		})
	}
	// A foreign fact precedes the own fact in the same canonical family; neither
	// its payload nor its global ordinal can replace/change own evidence.
	if _, err := f.db.Exec(`UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,ordinary_bodies}','[{"player_id":"foreign","command_id":"FOREIGN_CANARY"}]'::jsonb || (payload_json->'ai_observations'->'ordinary_bodies')) WHERE sequence=$1`, proof.Sequence); err != nil {
		t.Fatal(err)
	}
	beforeCalls := f.state.RetailRNG.Calls
	result := f.submit(t, step.CommandID, step.Command.Type, step.Command.Payload, step.Work)
	if f.state.RetailRNG.Calls != beforeCalls {
		t.Fatal("verification consumed RNG")
	}
	replay, err := f.service.ExecuteAICommand(ctx, "account-7", service.CommandRequest{GameID: 44, ExpectedRevision: in.Projection.Revision, IdempotencyKey: step.CommandID, CommandID: step.CommandID, Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work})
	var rp, original any
	rr, _ := json.Marshal(replay)
	or, _ := json.Marshal(result)
	json.Unmarshal(rr, &rp)
	json.Unmarshal(or, &original)
	if err != nil || !reflect.DeepEqual(rp, original) {
		t.Fatal("immutable receipt replay", err)
	}
	saved, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
	if err != nil || saved.Completed[0].Outcome.Revision != proof.Revision {
		t.Fatal("historical body was not coupled to memory", err)
	}
	raw, _ := json.Marshal(result)
	if bytes.Contains(raw, []byte("FOREIGN_CANARY")) || bytes.Contains(raw, []byte("strategic_checkpoint")) {
		t.Fatal("private evidence leaked into receipt")
	}
	f.reject(t, step.CommandID+"-stale", step.Command.Type, step.Command.Payload, step.Work)
	for _, kind := range []string{engine.CommandSetScienceRate, engine.CommandSetResearch, engine.CommandSetReadiness} {
		outcome := f.recover(t)
		in = f.input(t)
		facts, err := ai.EarlyCadenceHistoryTestFacts(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		next, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Facts: &facts, Outcomes: []ai.EarlyCadenceOutcome{outcome}})
		if err != nil || next.Command == nil || next.Command.Type != kind {
			t.Fatalf("next actual authenticated callback %s: %+v %v", kind, next, err)
		}
		f.submit(t, next.CommandID, next.Command.Type, next.Command.Payload, next.Work)
	}
	outcome := f.recover(t)
	in = f.input(t)
	done, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Outcomes: []ai.EarlyCadenceOutcome{outcome}})
	if err != nil || !done.Done || done.Command != nil || done.Work == nil {
		t.Fatal("cadence did not complete", done, err)
	}
	f.submit(t, "actual-ordinary-pass-after-five-bodies", engine.CommandPass, nil, done.Work)
	memory, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
	if err != nil || memory.Phase != ai.EarlyCadenceDone || len(memory.Completed) != 6 {
		t.Fatal("durable five-body cadence", err)
	}
}

func TestEvidenceGatewayActualPostgresQueuedAcceptanceCannotAuthenticateRawSuccessOrFailure(t *testing.T) {
	f := newEvidenceDatabase(t, "simultaneous")
	ctx := context.Background()
	in := f.input(t)
	c, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &c})
	if err != nil {
		t.Fatal(err)
	}
	f.submit(t, step.CommandID, step.Command.Type, step.Command.Payload, step.Work)
	for _, rejected := range []bool{false, true} {
		in = f.input(t)
		forged := ai.EvidenceGatewayForgedTestWork(t, in, rejected)
		f.reject(t, fmt.Sprintf("forged-outcome-%v", rejected), engine.CommandRoundComplete, nil, forged)
	}
}

// Actual queued research becomes unavailable after an earlier ordinary theft
// grants that same advance. This tests the real failed-body journal and strict
// request payload authentication, not an injected order.rejected notification.
func TestEvidenceGatewayActualPostgresRejectedScalarAfterTechnologyTheft(t *testing.T) {
	f := newEvidenceDatabase(t, "simultaneous", func(s *engine.State) {
		s.Tiles = append(s.Tiles, engine.Tile{ID: "evidence-adjacent", X: 1, Terrain: engine.TerrainPlains, OwnerID: "account-8", Open: true})
		for n := range s.Nations {
			nation := &s.Nations[n]
			if nation.ID == "account-7" {
				pw, sci := 58, 50
				nation.GovernmentID = "NEXT_G"
				nation.PublicWorksPercent = &pw
				nation.SciencePercent = &sci
			} else {
				nation.Advances = []string{"Z"}
			}
		}
		// Fixed authoritative action fixture: one ready own spy at an observed
		// foreign city. No ability/resources are granted by the evidence verifier.
		for n := range s.Units {
			if s.Units[n].OwnerID == "account-7" {
				s.Units[n].Effects = append(s.Units[n].Effects, engine.Effect{ID: "evidence-spy", Kind: engine.EffectSpecialSteal, Value: 100})
				s.Units[n].Movement = 800
				s.Cities = []engine.City{{ID: "evidence-target", OwnerID: "account-8", TileID: "evidence-adjacent", Population: 1, Happiness: 100}}
				break
			}
		}
	})
	ctx := context.Background()
	var spy string
	for _, u := range f.state.Units {
		if u.OwnerID == "account-7" {
			spy = u.ID
			break
		}
	}
	payload, _ := json.Marshal(engine.SpecialActionPayload{UnitID: spy, CityID: "evidence-target"})
	// Research has ordinary opaque unit ordering metadata so the real queued
	// theft body precedes it. The scalar body remains exactly advance_id Z.
	// This is a command-resolution fixture, not a source AI ordering claim.
	in := f.input(t)
	c, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &c})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetResearch {
		draft := in
		if step.Work != nil {
			draft.Work = &step.Work.Next
		}
		m, _ := ai.StrategicCheckpointFromWork(ctx, draft)
		t.Fatalf("fixture must reach research: %+v %v memory=%+v research=%+v fiscal=%+v", step, err, m, in.Projection.Research, in.Projection.Diplomacy.FiscalRates)
	}
	researchBody := []byte(`{"advance_id":"Z","unit_id":"zz-last","ignored":"PRIVATE_CALLER_CANARY"}`)
	f.submit(t, step.CommandID, step.Command.Type, researchBody, step.Work)
	f.submit(t, "actual-earlier-theft", engine.CommandStealTechnology, payload, nil)
	// Close actual ordinary planning; enemy body needs no AI checkpoint and is
	// applied by the same engine before persisting its real accepted parent.
	f.submit(t, "close-theft-own", engine.CommandRoundComplete, nil, nil)
	next, events, _, err := engine.Apply(f.state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "close-theft-enemy", ActorPlayerID: "account-8", Type: engine.CommandRoundComplete}, f.state.Rules, f.sources)
	if err != nil {
		t.Fatal(err)
	}
	f.persist(t, next, events)
	f.reload(t)
	in = f.input(t)
	page, err := f.gateway.RejectionObservationHistory(ctx, 44, "account-7", in.EventSequence, ai.RejectionHistoryCursor{ActorOrdinal: -1}, 128)
	if err != nil || !page.Complete {
		t.Fatal("real rejected source", err)
	}
	var entry *ai.RejectionHistoryEntry
	for n := range page.Rejections {
		if page.Rejections[n].Observation.Notification.CommandID == step.CommandID {
			entry = &page.Rejections[n]
		}
	}
	if entry == nil || string(entry.Observation.CommandPayload) != `{"advance_id":"Z"}` {
		t.Fatalf("actual failed scalar missing normalized request: %+v", page.Rejections)
	}
	rejected, err := ai.EarlyCadenceOutcomeFromRejection(ctx, in, *entry)
	if err != nil {
		t.Fatal(err)
	}
	progress, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Outcomes: []ai.EarlyCadenceOutcome{rejected}})
	if err != nil || progress.Work == nil || progress.Command != nil {
		t.Fatal("old invocation should produce only authenticated pure recovery", progress, err)
	}
	bad := ai.EvidenceGatewayMutateTestWork(t, progress.Work, func(m *ai.StrategicCheckpoint) {
		m.Completed[3].Outcome.Rejection.Observation.CommandPayload = []byte(`{"advance_id":"A"}`)
	})
	f.reject(t, "substitute-rejected-payload", engine.CommandRoundComplete, nil, bad)
	var originalParent string
	if err := f.db.Get(&originalParent, `SELECT payload_json::text FROM gameplay_events WHERE sequence=$1`, entry.Sequence); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"missing-old-payload", "wrong-parent-pin", "duplicate-body", "oversized-body"} {
		if _, err := f.db.Exec(`UPDATE gameplay_events SET payload_json=$1::jsonb WHERE sequence=$2`, originalParent, entry.Sequence); err != nil {
			t.Fatal(err)
		}
		var query string
		switch kind {
		case "missing-old-payload":
			query = `UPDATE gameplay_events SET payload_json=payload_json #- '{ai_observations,rejections,0,command_payload}' WHERE sequence=$1`
		case "wrong-parent-pin":
			query = `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,catalog_hash}','"foreign"'::jsonb) WHERE sequence=$1`
		case "duplicate-body":
			query = `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,rejections}',(payload_json->'ai_observations'->'rejections') || (payload_json->'ai_observations'->'rejections')) WHERE sequence=$1`
		case "oversized-body":
			query = `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,rejections,0,oversized}',to_jsonb(repeat('x',70000))) WHERE sequence=$1`
		}
		if _, err := f.db.Exec(query, entry.Sequence); err != nil {
			t.Fatal(err)
		}
		f.reject(t, "reject-"+kind, engine.CommandRoundComplete, nil, progress.Work)
	}
	if _, err := f.db.Exec(`UPDATE gameplay_events SET payload_json=$1::jsonb WHERE sequence=$2`, originalParent, entry.Sequence); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,rejections}','[{"player_id":"foreign","notification":{"command_id":"FOREIGN_CANARY"}}]'::jsonb || (payload_json->'ai_observations'->'rejections')) WHERE sequence=$1`, entry.Sequence); err != nil {
		t.Fatal(err)
	}
	// Parent owns old-invocation reconciliation. This real next action only
	// persists the already justified recovery, without inventing source facts.
	f.submit(t, "persist-actual-rejection", engine.CommandRoundComplete, nil, progress.Work)
	saved, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
	if err != nil || saved.Completed[3].Outcome.Rejection == nil {
		t.Fatal("positive rejected proof was not persisted", err)
	}
}
