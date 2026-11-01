package service

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func nativeLifecycleServiceFixture(t *testing.T, configure ...func(*rules.RuntimeRules)) engine.State {
	t.Helper()
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: map[string][]byte{
		"UnitBuildLists.txt": []byte(`U {}`), "BuildingBuildLists.txt": []byte(`B {}`), "WonderBuildLists.txt": []byte(`W {}`), "AdvanceLists.txt": []byte(`A {}`), "ImprovementLists.txt": []byte(`I {}`), "BuildListSequences.txt": []byte(`S {}`), "Goals.txt": []byte(`G {}`), "strategies.txt": []byte(`STRATEGY {}`), "personalities.txt": []byte(`MALE { Discovery:Scientist } FEMALE { Discovery:Diplomatic }`), "diplomacyproposal.txt": []byte(`P {}`), "diplomacythreat.txt": []byte(`T {}`), "diplomacy.txt": []byte(`D {}`)}})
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
	rt, err := rules.CompileRuntime(pin.CanonicalJSON, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	rt.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	rt.NativePersonalities = &rules.RuntimeNativePersonalities{Version: rules.NativeCivilizationPersonalitiesVersion, CatalogHash: program.ContentHash(), SourceHash: strings.Repeat("a", 64), Civilizations: []rules.NativeCivilizationPersonalities{{ID: "BARBARIAN", Male: "MALE", Female: "FEMALE"}, {ID: "CIV", Male: "MALE", Female: "FEMALE"}}}
	for _, apply := range configure {
		apply(&rt)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	s := controllerInputState(t)
	s.Revision = 0
	s.EventSequence = 0
	s.Cities = nil
	s.Units = nil
	s.Armies = nil
	s.AIControl.Players = nil
	s.Rules = engine.RulesPin{Version: rt.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	s.AIControl.RulesHash = hash
	s.AIControl.CatalogHash = program.ContentHash()
	s.Nations = nil
	for i := range s.Players {
		slot := i + 1
		s.Players[i].NativeIndex = &slot
		s.Nations = append(s.Nations, engine.Nation{ID: s.Players[i].NationID, CivilizationID: "CIV"})
	}
	s.Tiles = []engine.Tile{{ID: "home", X: 0, Y: 0, Terrain: engine.TerrainPlains, Open: true}, {ID: "next", X: 1, Y: 0, Terrain: engine.TerrainPlains, Open: true}}
	for _, p := range s.Players {
		if err := engine.InitializeNativePlayerIdentity(&s, p.ID, rules.NativeGenderMale, program); err != nil {
			t.Fatal(err)
		}
	}
	if err := engine.InitializeNativeDiplomaticGenesis(&s, program); err != nil {
		t.Fatal(err)
	}
	if err := engine.InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	if rt.NativeArmyRosterVersion != "" {
		if err := engine.InitializeNativeArmyRoster(&s); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"z", "a"} {
		s.Units = append(s.Units, engine.Unit{ID: id, TypeID: rt.Units[0].ID, OwnerID: "account-7", TileID: "home", Domain: engine.DomainLand, Movement: 2, MaxMovement: 2, Health: 1, MaxHealth: 1})
		if err := engine.NativePhysicalUnitAppended(&s, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range s.Players {
		if err := engine.InitializeNativeLifecycleJournal(&s, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	return s
}
func TestNativeLifecycleProjectionOnlyOwnImmutableBaselineAndCurrentHighwater(t *testing.T) {
	s := nativeLifecycleServiceFixture(t)
	view, err := visibility.Project(s, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	if view.NativeLifecycle == nil || view.NativeLifecycle.LastMutation != 0 || !reflect.DeepEqual(view.NativeLifecycle.Baseline.UnitIDs, []string{"z", "a"}) {
		t.Fatal("initial own source cohort missing", view.NativeLifecycle)
	}
	foreign, err := visibility.Project(s, "account-8")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(foreign.NativeLifecycle)
	if bytes.Contains(raw, []byte(`"z"`)) || bytes.Contains(raw, []byte(`"a"`)) {
		t.Fatal("foreign own initial cohort leak")
	}
	view.NativeLifecycle.Baseline.UnitIDs[0] = "alias"
	fresh, _ := engine.OwnNativeLifecycleCursor(s, "account-7")
	if fresh.Baseline.UnitIDs[0] != "z" {
		t.Fatal("projected baseline aliases authority")
	}
}

// Actual ordinary create/leave/move/disband, canonical restart after EACH, then
// real TEMP JSONB -> SAME bounded actor-before-number gateway. No user tables.
func TestNativeLifecycleActualPostgresHistoryRestartAndForeignNoninterference(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CTP_AI_HISTORY_POSTGRES_DSN for TEMP-only native lifecycle history")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, ddl := range []string{`CREATE TEMP TABLE gameplay_events(game_id bigint,sequence bigint,revision bigint,payload_json jsonb,PRIMARY KEY(game_id,sequence))`, `CREATE TEMP TABLE world_turn_states(game_id bigint PRIMARY KEY,state_schema_version int,revision bigint,last_event_sequence bigint,canonical_state_json jsonb)`, `CREATE TEMP TABLE world_snapshots(game_id bigint PRIMARY KEY,ruleset_canonical_json jsonb,ruleset_content_hash text,ruleset_version text)`} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	state := nativeLifecycleServiceFixture(t)
	state, err = engine.InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.InitializeAIPhysicalBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	for i, body := range []struct{ kind, payload string }{{engine.CommandArmyCreate, `{"army_id":"ordered","unit_ids":["z","a"]}`}, {engine.CommandArmyLeave, `{"army_id":"ordered","unit_id":"a"}`}, {engine.CommandMoveUnit, `{"unit_id":"a","path":["next"]}`}, {engine.CommandDisband, `{"unit_id":"z"}`}} {
		next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: body.kind, ActorPlayerID: "account-7", Type: body.kind, Payload: []byte(body.payload)}, state.Rules, sources)
		if err != nil {
			t.Fatal(i, err)
		}
		for _, e := range events {
			raw, _ := json.Marshal(e)
			if _, err := db.ExecContext(ctx, `INSERT INTO gameplay_events VALUES(44,$1,$2,$3::jsonb)`, e.Sequence, next.Revision, string(raw)); err != nil {
				t.Fatal(err)
			}
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_turn_states VALUES(44,1,$1,$2,$3::jsonb)`, state.Revision, state.EventSequence, string(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO world_snapshots VALUES(44,$1::jsonb,$2,$3)`, string(state.Rules.Definitions), state.Rules.ContentHash, state.Rules.Version); err != nil {
		t.Fatal(err)
	}
	gateway := NewAIGateway(New(store.New(db), sources))
	page, err := gateway.NativeLifecycleObservationHistory(ctx, 44, "account-7", 4, ai.NativeLifecycleHistoryCursor{ActorOrdinal: -1}, 1)
	if err != nil || page.Complete || len(page.Mutations) != 1 || page.Mutations[0].Observation.Mutation != 1 || page.Next.ActorOrdinal != 0 || page.Next.Sequence != 1 {
		t.Fatal("actual source prefix", page, err)
	}
	before, _ := json.Marshal(page)
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,lifecycle}','[{"ordinal":999,"player_id":"foreign","PRIVATE_FOREIGN_CANARY":{"roster":9000}}]'::jsonb || (payload_json->'ai_observations'->'lifecycle'))`); err != nil {
		t.Fatal(err)
	}
	changed, err := gateway.NativeLifecycleObservationHistory(ctx, 44, "account-7", 4, ai.NativeLifecycleHistoryCursor{ActorOrdinal: -1}, 1)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(changed)
	if !bytes.Equal(before, after) || bytes.Contains(after, []byte("CANARY")) {
		t.Fatal("foreign callbacks changed own page")
	}
	tail, err := gateway.NativeLifecycleObservationHistory(ctx, 44, "account-7", 4, page.Next, 128)
	if err != nil || !tail.Complete || len(tail.Mutations) != 4 || tail.Mutations[3].Observation.Kind != "unit-removed" || tail.Mutations[3].Observation.Mutation != 5 {
		t.Fatal("actual ordered own callback continuation", tail, err)
	}
	input, err := gateway.ControllerInput(ctx, 44, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	memory, err := ai.InitializeObservedNativeLifecycle(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	memory, err = ai.ReplayObservedNativeLifecycle(ctx, input, memory, page)
	if err != nil {
		t.Fatal("actual partial native callback replay", err)
	}
	if known, err := ai.ReconcileObservedNativeLifecycle(ctx, input, memory); err != nil || known {
		t.Fatal("partial page certified current physical roster", known, err)
	}
	if _, known, err := ai.FreezeObservedNativeTaskCohorts(ctx, input, memory, []string{"unit:a"}); err != nil || known {
		t.Fatal("partial actual SQL history froze a current task cohort", known, err)
	}
	encoded, err := ai.EncodeObservedNativeLifecycle(ctx, input, memory)
	if err != nil {
		t.Fatal(err)
	}
	memory, err = ai.DecodeObservedNativeLifecycle(ctx, input, encoded)
	if err != nil {
		t.Fatal(err)
	}
	memory, err = ai.ReplayObservedNativeLifecycle(ctx, input, memory, tail)
	if err != nil {
		t.Fatal("actual native callback continuation", err)
	}
	if known, err := ai.ReconcileObservedNativeLifecycle(ctx, input, memory); err != nil || !known {
		t.Fatal("actual source/current physical reconciliation", known, err)
	}
	if len(memory.Members) != 1 || memory.Members[0].UnitID != "a" || memory.Members[0].ArrivalMutation != 0 || len(memory.Armies) != 0 {
		t.Fatal("actual source removal/group replay retained wrong current lineage", memory)
	}
	cohorts, known, err := ai.FreezeObservedNativeTaskCohorts(ctx, input, memory, []string{"unit:a"})
	if err != nil || !known || len(cohorts) != 1 || len(cohorts[0].Members) != 1 || cohorts[0].Members[0].ArrivalMutation != 0 || cohorts[0].Members[0].Reference == nil || cohorts[0].Members[0].Reference.TileID != "next" {
		t.Fatal("actual actor-filtered SQL replay lost frozen source reference", cohorts, err)
	}
	if _, known, err := ai.FreezeObservedNativeTaskCohorts(ctx, input, memory, []string{"unit:z"}); known || err == nil {
		t.Fatal("actual removed source member still froze a task cohort")
	}
	bodies, err := gateway.PhysicalBodyObservationHistory(ctx, 44, "account-7", 4, ai.PhysicalBodyHistoryCursor{ActorOrdinal: -1}, 128)
	if err != nil || !bodies.Complete || len(bodies.Bodies) != 4 {
		t.Fatal("actual body spans", bodies, err)
	}
	for i, bounds := range [][2]uint64{{0, 2}, {2, 3}, {3, 4}, {4, 5}} {
		span := bodies.Bodies[i].Observation.Lifecycle
		if span == nil || span.BeforeMutation != bounds[0] || span.AfterMutation != bounds[1] {
			t.Fatal("actual body/callback span mismatch", i, span)
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,physical_bodies,0,lifecycle,native_identity_hash}',to_jsonb($1::text)) WHERE sequence=1`, strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := gateway.PhysicalBodyObservationHistory(ctx, 44, "account-7", 4, ai.PhysicalBodyHistoryCursor{ActorOrdinal: -1}, 128); err == nil {
		t.Fatal("substituted participant birth admitted as actual body span")
	}
	if _, err := db.ExecContext(ctx, `UPDATE gameplay_events SET payload_json=jsonb_set(payload_json,'{ai_observations,lifecycle,1,native_identity_hash}',to_jsonb($1::text)) WHERE sequence=1`, strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := gateway.NativeLifecycleObservationHistory(ctx, 44, "account-7", 4, ai.NativeLifecycleHistoryCursor{ActorOrdinal: -1}, 128); err == nil {
		t.Fatal("foreign actual participant birth was admitted as own lifecycle source")
	}
}

func TestNativePhysicalProjectionActualCurrentArmyAndActorOrderNotSortedSnapshot(t *testing.T) {
	s := nativeLifecycleServiceFixture(t)
	sources := engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "group", ActorPlayerID: "account-7", Type: engine.CommandArmyCreate, Payload: []byte(`{"army_id":"actual","unit_ids":["z","a"]}`)}
	next, _, _, err := engine.Apply(s, command, s.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	view, err := visibility.Project(next, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	order := view.NativePhysicalOrder
	if order == nil || !reflect.DeepEqual(order.UnitIDs, []string{"z", "a"}) || len(order.Armies) != 1 || !reflect.DeepEqual(order.Armies[0].UnitIDs, []string{"z", "a"}) {
		t.Fatal("source current order sorted/reconstructed", order)
	}
	other, err := visibility.Project(next, "account-8")
	if err != nil {
		t.Fatal(err)
	}
	if other.NativePhysicalOrder == nil || other.NativePhysicalOrder.UnitIDs == nil || len(other.NativePhysicalOrder.UnitIDs) != 0 || len(other.NativePhysicalOrder.Armies) != 0 || len(other.NativePhysicalOrder.Cells) != 0 {
		t.Fatal("foreign group membership crossed current own DTO", other.NativePhysicalOrder)
	}
	order.Armies[0].UnitIDs[0] = "alias"
	order.UnitIDs[0] = "alias"
	fresh, err := engine.OwnNativePhysicalOrder(next, "account-7")
	if err != nil || fresh.Armies[0].UnitIDs[0] != "z" || fresh.UnitIDs[0] != "z" {
		t.Fatal("current projection aliases canonical source arrays", fresh, err)
	}
}
