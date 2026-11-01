package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func nativeDiplomaticHistoryState(t *testing.T) engine.State {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte("ROOT {}")
	}
	files["personalities.txt"] = []byte("P0 {} P { Trustworthiness:Lawful ThreatFollowThrough 0.5 }")
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(pin.CanonicalJSON, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
	runtime.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	runtime.RandomPolicy = ctp2rng.Version
	runtime.NativePersonalities, err = rules.ImportNativeCivilizationPersonalities([]byte("CIV {\n CIV_PERSONALITY_MALE P\n CIV_PERSONALITY_FEMALE P\n }"), program)
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	s := controllerInputState(t)
	s.AIControl.Players = nil
	s.Rules = engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}
	s.AIControl.RulesHash = hash
	s.AIControl.CatalogHash = program.ContentHash()
	rng := ctp2rng.New(123)
	s.RetailRNG = &rng
	s.Nations = []engine.Nation{{ID: "nation-a", CivilizationID: "CIV"}, {ID: "nation-b", CivilizationID: "CIV"}}
	for n := range s.Players {
		index := n + 1
		s.Players[n].NativeIndex = &index
	}
	for _, player := range s.Players {
		if err := engine.InitializeNativePlayerIdentity(&s, player.ID, rules.NativeGenderMale, program); err != nil {
			t.Fatal(err)
		}
	}
	if err := engine.InitializeNativeDiplomaticGenesis(&s, program); err != nil {
		t.Fatal(err)
	}
	s, err = engine.InitializeDiplomaticProtocol(s, program)
	if err != nil {
		t.Fatal(err)
	}
	s, err = engine.InitializeDiplomaticHistoryV3(s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Actual ordinary bodies -> JSONB -> production gateway/SQL/closed V3 admission.
// Source AddAgreement FIRST then SECOND; AddThreat FIFO; SetDiplomaticState war
// before embargo. Source seed123, Lawful P: zero draws; counter peace+trade are
// both actually enacted, later war closes them. One-entry pages must resume the
// actual multi-fact follow-through parent without a canonical/global ordinal.
func TestDiplomaticV3ActualPostgresGatewayCounterThreatFollowThrough(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set disposable CTP_AI_HISTORY_POSTGRES_DSN for V3 gateway acceptance")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, ddl := range []string{
		`CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`,
		`CREATE TEMP TABLE world_turn_states(game_id bigint PRIMARY KEY,state_schema_version integer,revision bigint,last_event_sequence bigint,canonical_state_json jsonb)`,
		`CREATE TEMP TABLE world_snapshots(game_id bigint PRIMARY KEY,ruleset_canonical_json jsonb,ruleset_content_hash text,ruleset_version text)`,
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	s := nativeDiplomaticHistoryState(t)
	apply := func(actor, kind, body string) {
		t.Helper()
		c := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("actual-%d-%s", s.EventSequence+1, kind), ActorPlayerID: actor, Type: kind, Payload: json.RawMessage(body)}
		next, events, _, err := engine.Apply(s, c, s.Rules, engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}})
		if err != nil {
			t.Fatal(err)
		}
		s = next
		for _, event := range events {
			raw, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, event.Sequence, s.Revision, string(raw)); err != nil {
				t.Fatal(err)
			}
		}
	}
	apply("account-7", engine.CommandEstablishContact, `{"target_player_id":"account-8"}`)
	apply("account-7", engine.CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"account-8","kind":"peace"}`)
	apply("account-8", engine.CommandCounterAgreement, `{"proposal_id":"dip:1:2:1","second":{"kind":"trade"}}`)
	apply("account-7", engine.CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
	apply("account-7", engine.CommandProposeAgreement, `{"proposal_id":"dip:1:2:2","target_player_id":"account-8","kind":"trade"}`)
	apply("account-8", engine.CommandRespondAgreement, `{"proposal_id":"dip:1:2:2","accept":false}`)
	apply("account-7", engine.CommandThreatenAgreement, `{"proposal_id":"dip:1:2:2","threat":{"kind":"declare-war"}}`)
	apply("account-8", engine.CommandRespondThreat, `{"proposal_id":"dip:1:2:2","accept":false}`)
	if err := engine.BeginNativeDiplomaticPolicyPhase(ctx, &s, "account-7"); err != nil {
		t.Fatal(err)
	}
	inspector, err := engine.NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	phase := inspector.OwnNativeDiplomacy("account-7").PolicyPhase
	payload, err := json.Marshal(map[string]any{"target_player_id": "account-8", "phase_generation": phase.Generation, "threats": phase.Eligible})
	if err != nil {
		t.Fatal(err)
	}
	apply("account-7", engine.CommandDiplomaticFollowThrough, string(payload))
	canonical, err := engine.CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_turn_states VALUES(44,1,$1,$2,$3::jsonb)`, s.Revision, s.EventSequence, string(canonical)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3)`, string(s.Rules.Definitions), s.Rules.ContentHash, s.Rules.Version); err != nil {
		t.Fatal(err)
	}
	gateway := NewAIGateway(New(store.New(db), engine.Sources{}))
	collect := func(owner string) []ai.DiplomaticHistoryEntry {
		t.Helper()
		cursor := ai.DiplomaticHistoryCursor{ActorOrdinal: -1}
		all := []ai.DiplomaticHistoryEntry{}
		for calls := 0; calls < 32; calls++ {
			page, err := gateway.DiplomaticObservationHistoryV3(ctx, 44, owner, s.EventSequence, cursor, 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Diplomacy) > 1 {
				t.Fatal("page bound ignored")
			}
			all = append(all, page.Diplomacy...)
			if page.Complete {
				return all
			}
			if page.Next == cursor {
				t.Fatal("gateway continuation stalled")
			}
			cursor = page.Next
		}
		t.Fatal("V3 gateway did not exhaust bounded real history")
		return nil
	}
	own := collect("account-7")
	peer := collect("account-8")
	accepted, followed, peerFollow := false, false, false
	for _, entry := range own {
		f := entry.Observation
		if f.Native == nil {
			continue
		}
		if e := f.Native.Negotiation; e != nil && e.Stage == "accepted" {
			accepted = reflect.DeepEqual(e.Enacted, []engine.DiplomaticTerm{{Kind: "peace"}, {Kind: "trade"}}) && len(e.Pacts) == 2
		}
		if e := f.Native.FollowThrough; e != nil {
			followed = e.WarDeclared && len(e.Removed) == 1 && e.Removed[0] == "dip:1:2:2:threat:declare-war"
		}
	}
	for _, entry := range peer {
		if entry.Observation.Native != nil && entry.Observation.Native.FollowThrough != nil {
			peerFollow = true
		}
	}
	if !accepted || !followed || peerFollow || s.RetailRNG.Calls != 0 {
		t.Fatal("actual effects/owner-only follow-through/no-draw lost", accepted, followed, peerFollow, s.RetailRNG.Calls)
	}
	before, _ := json.Marshal(own)
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,diplomacy}','[{"ordinal":999,"player_id":"foreign","kind":"FOREIGN_V3_CANARY"}]'::jsonb || (payload_json->'ai_observations'->'diplomacy'))`); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(collect("account-7"))
	if !bytes.Equal(before, after) || bytes.Contains(after, []byte("CANARY")) {
		t.Fatal("foreign insertion changed actor bytes/ordinals/frontier")
	}
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM gameplay_events WHERE sequence=$1`, s.EventSequence); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	after, _ = json.Marshal(collect("account-7"))
	if !bytes.Equal(before, after) {
		t.Fatal("rollback changed accepted history")
	}
}
