package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Genuine empty-frontier birth/physical appends, not snapshot migration. This
// fixture exercises source cohort capture only, not scheduler phase permission.
func schedulerNativeCohortFixture(t *testing.T, twoCities ...bool) (engine.State, ControllerInput, ObservedNativeLifecycle) {
	t.Helper()
	state, _ := schedulerRuntimeFixture(t)
	program, _ := settlementRuntimeProgram(t)
	rt, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	rt.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
	rt.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	rt.NativePersonalities = &rules.RuntimeNativePersonalities{Version: rules.NativeCivilizationPersonalitiesVersion, CatalogHash: program.ContentHash(), SourceHash: strings.Repeat("a", 64), Civilizations: []rules.NativeCivilizationPersonalities{{ID: "CIV", Male: "ROOT", Female: "ROOT"}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	state.Phase.Turn, state.Revision, state.EventSequence = 1, 0, 0
	state.Cities, state.Units = nil, nil
	state.AIControl.Players = nil
	for i := range state.Players {
		slot := i + 1
		state.Players[i].NativeIndex = &slot
		for n := range state.Nations {
			if state.Nations[n].ID == state.Players[i].NationID {
				state.Nations[n].CivilizationID = "CIV"
			}
		}
		if err := engine.InitializeNativePlayerIdentity(&state, state.Players[i].ID, rules.NativeGenderMale, program); err != nil {
			t.Fatal(err)
		}
	}
	if err := engine.InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		t.Fatal(err)
	}
	if err := engine.InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	if err := engine.InitializeNativeArmyRoster(&state); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"z", "a", "carrier", "cargo-z", "cargo-a"} {
		u := engine.Unit{ID: id, TypeID: "S", OwnerID: "own", TileID: "t0-2", Domain: engine.DomainLand, Movement: 200, MaxMovement: 200, Health: 10, MaxHealth: 10}
		u.Effects = []engine.Effect{{Kind: engine.EffectSettler}}
		if len(twoCities) > 0 && twoCities[0] && id == "a" {
			u.TileID = "t5-2"
		}
		if id == "carrier" {
			u.CargoCapacity = 3
			u.CargoDomains = []string{engine.DomainLand}
		}
		state.Units = append(state.Units, u)
		if err := engine.NativePhysicalUnitAppended(&state, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := engine.InitializeNativeLifecycleJournal(&state, "own"); err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	memory, err := InitializeObservedNativeLifecycle(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return state, in, memory
}
func schedulerNativeCohortApply(t *testing.T, state engine.State, memory ObservedNativeLifecycle, id, kind, payload string) (engine.State, ControllerInput, ObservedNativeLifecycle) {
	t.Helper()
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource(id), RNG: noSettlementCheckpointRNG{}}
	next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: 1, ID: id, ActorPlayerID: "own", Type: kind, Payload: []byte(payload)}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	next, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, next)
	page := NativeLifecycleHistoryPage{Schema: NativeLifecycleHistoryPageVersion, GameID: in.GameID, PlayerID: "own", RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, ThroughSequence: in.EventSequence, From: memory.Cursor, Next: NativeLifecycleHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, Complete: true, Mutations: []NativeLifecycleHistoryEntry{}}
	for _, event := range events {
		if event.AIObservations != nil {
			for _, fact := range event.AIObservations.Lifecycle {
				if fact.PlayerID == "own" {
					page.Mutations = append(page.Mutations, NativeLifecycleHistoryEntry{Sequence: event.Sequence, Revision: next.Revision, Observation: fact})
				}
			}
		}
	}
	observed, err := ReplayObservedNativeLifecycle(context.Background(), in, memory, page)
	if err != nil {
		t.Fatal(err)
	}
	return next, in, observed
}
func TestSchedulerNativeCohortsFreezeActualSourceArmyAndCargoOrderWithArrival(t *testing.T) {
	ctx := context.Background()
	state, _, memory := schedulerNativeCohortFixture(t)
	state, _, memory = schedulerNativeCohortApply(t, state, memory, "group", engine.CommandArmyCreate, `{"army_id":"source-group","unit_ids":["z","a","carrier"]}`)
	state, _, memory = schedulerNativeCohortApply(t, state, memory, "load-z", engine.CommandEmbark, `{"unit_id":"cargo-z","transport_id":"carrier"}`)
	_, in, memory := schedulerNativeCohortApply(t, state, memory, "load-a", engine.CommandEmbark, `{"unit_id":"cargo-a","transport_id":"carrier"}`)
	cohorts, known, err := FreezeObservedNativeTaskCohorts(ctx, in, memory, []string{"army:source-group"})
	if err != nil || !known || len(cohorts) != 1 {
		t.Fatal(cohorts, known, err)
	}
	got := cohorts[0]
	if !reflect.DeepEqual(got.UnitIDs, []string{"z", "a", "carrier"}) || !reflect.DeepEqual(got.CargoIDs, []string{"cargo-z", "cargo-a"}) || len(got.Members) != 5 {
		t.Fatal("source order replaced by ID sort", got)
	}
	for i, u := range got.Members {
		if u.ArrivalMutation != 0 || u.UnitID != append(got.UnitIDs, got.CargoIDs...)[i] || u.Reference == nil || u.Reference.TypeID != "S" {
			t.Fatal("actual initial arrival/reference lost", u)
		}
	}
	before, _ := json.Marshal(memory)
	got.Members[0].Reference.TypeID = "borrowed"
	got.UnitIDs[0] = "borrowed"
	again, known, err := FreezeObservedNativeTaskCohorts(ctx, in, memory, []string{"army:source-group"})
	after, _ := json.Marshal(memory)
	if err != nil || !known || again[0].UnitIDs[0] != "z" || again[0].Members[0].Reference.TypeID != "S" || string(before) != string(after) {
		t.Fatal("frozen cohort aliases input/output", err)
	}
}
func TestSchedulerNativeCohortsRequireCompleteCurrentReplayAndNeverBorrowAliases(t *testing.T) {
	ctx := context.Background()
	_, in, memory := schedulerNativeCohortFixture(t)
	for _, kind := range []string{"missing-physical", "missing-history", "pending-history", "old-frontier", "foreign-agent", "duplicate-agent", "army-alias"} {
		t.Run(kind, func(t *testing.T) {
			current := in
			observed := memory
			agents := []string{"unit:z"}
			switch kind {
			case "missing-physical":
				current.Projection.NativePhysicalOrder = nil
			case "missing-history":
				current.Projection.NativeLifecycle = nil
			case "pending-history":
				observed.Draining = true
			case "old-frontier":
				current.EventSequence++
			case "foreign-agent":
				agents = []string{"unit:foreign"}
			case "duplicate-agent":
				agents = []string{"unit:z", "unit:z"}
			case "army-alias":
				agents = []string{"army:unknown"}
			}
			_, known, err := FreezeObservedNativeTaskCohorts(ctx, current, observed, agents)
			if known || (err == nil && kind != "missing-physical" && kind != "old-frontier" && kind != "pending-history") {
				t.Fatal("unknown/rebound cohort admitted", known, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := FreezeObservedNativeTaskCohorts(ctx, in, memory, []string{"unit:z"}); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestSchedulerNativeCohortsFreezePositiveActualOrdinaryBirthNotInitialZero(t *testing.T) {
	ctx := context.Background()
	state, _, memory := schedulerNativeCohortFixture(t, true)
	state, _, memory = schedulerNativeCohortApply(t, state, memory, "found-first", engine.CommandFoundCity, `{"unit_id":"z","city_id":"first-city","name":"First"}`)
	state, _, memory = schedulerNativeCohortApply(t, state, memory, "found-second", engine.CommandFoundCity, `{"unit_id":"a","city_id":"second-city","name":"Second"}`)
	next, in, memory := schedulerNativeCohortApply(t, state, memory, "real-disband-city", engine.CommandDisbandCity, `{"city_id":"first-city"}`)
	newID, newArmy := "", ""
	for _, u := range next.Units {
		if u.TileID == "t0-2" && u.ID != "carrier" && u.ID != "cargo-z" && u.ID != "cargo-a" {
			newID, newArmy = u.ID, u.ArmyID
		}
	}
	if newID == "" {
		t.Fatal("ordinary city body did not actually create replacement")
	}
	cohorts, known, err := FreezeObservedNativeTaskCohorts(ctx, in, memory, []string{"army:" + newArmy})
	if err != nil || !known || len(cohorts) != 1 || cohorts[0].Members[0].ArrivalMutation == 0 || cohorts[0].Members[0].ArrivalMutation != 3 {
		t.Fatal("actual postbaseline unit birth rebound initial source cohort", cohorts, err)
	}
	raw, _ := json.Marshal(cohorts)
	var restarted []ObservedNativeTaskCohort
	if err := json.Unmarshal(raw, &restarted); err != nil || !reflect.DeepEqual(restarted, cohorts) {
		t.Fatal("birth reference lost after source request codec", err)
	}
}

func TestSchedulerNativeCohortsCannotFreezeUnboundedInitialSnapshotReference(t *testing.T) {
	state, in, memory := schedulerNativeCohortFixture(t)
	for n := range in.Projection.Units {
		if in.Projection.Units[n].ID == "z" {
			in.Projection.Units[n].TypeID = strings.Repeat("x", 4097)
		}
	}
	if _, known, err := FreezeObservedNativeTaskCohorts(context.Background(), in, memory, []string{"army:" + state.Units[0].ArmyID}); known || err == nil {
		t.Fatal("unbounded initial unknown reference became immutable cohort")
	}
}
