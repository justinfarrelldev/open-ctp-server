package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeLatePhysicalBirthFixture(t *testing.T, configure ...func(*rules.RuntimeRules)) State {
	t.Helper()
	state := nativeParticipantLifecycleFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	for _, option := range configure {
		option(runtime)
	}
	profiles, err := rules.RetailRiskProfiles()
	if err != nil {
		t.Fatal(err)
	}
	risk := profiles[1]
	risk.FirstTurn, risk.LastTurn, risk.MaxHutBarbarians, risk.RankMin, risk.RankMax = 0, 350, 2, 1, 0
	runtime.Risk = &risk
	runtime.Units = []rules.RuntimeUnitDefinition{{ID: "warrior", Domain: DomainLand, Attack: 10, Defense: 10, Strength: 1, Armor: 1, Firepower: 1, Health: 10, Movement: 100}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	state.Tiles = nil
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			state.Tiles = append(state.Tiles, Tile{ID: fmtTile(x, y), X: x, Y: y, Terrain: TerrainPlains, Open: true})
		}
	}
	state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	if runtime.NativeArmyRosterVersion != "" {
		if err := InitializeNativeArmyRoster(&state); err != nil {
			t.Fatal(err)
		}
	}
	state.Units = []Unit{{ID: "traveller", TypeID: "warrior", OwnerID: "human", TileID: fmtTile(0, 1), Domain: DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10}}
	if err := NativePhysicalUnitAppended(&state, "traveller"); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeObserverLifecycle(&state, "human"); err != nil {
		t.Fatal(err)
	}
	if runtime.NativePhysicalQueueVersion != "" {
		if err := InitializeNativeLifecycleJournal(&state, "human"); err != nil {
			t.Fatal(err)
		}
	}
	state.Phase.Turn, state.Revision, state.EventSequence = 9, 42, 71
	state.Barbarians = &BarbarianState{PlayerID: "actual-managed-neutral"}
	for i := range state.Tiles {
		if state.Tiles[i].ID == fmtTile(1, 1) {
			state.Tiles[i].Ruin = &Ruin{Profile: VillageRuinProfile, TypeRoll: 0, ValueRoll: 0}
		}
	}
	return state
}

// Actual source AddBarbarians creates source0 only when a real unit can spawn.
// The ordinary ruin body must bind physical actor BEFORE append, then baseline
// the genuine initial cohort ONCE. Later spawns are not a new source birth.
func TestNativeLateNeutralOrdinaryRuinBirthPhysicalAndObserverCohort(t *testing.T) {
	state := nativeLatePhysicalBirthFixture(t)
	body, _ := json.Marshal(map[string]any{"unit_id": "traveller", "path": []string{fmtTile(1, 1)}})
	command := Command{SchemaVersion: CommandSchemaV1, ID: "late-real-birth", ActorPlayerID: "human", Type: CommandMoveUnit, Payload: body}
	before, _ := CanonicalStateJSON(state)
	next, _, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	ids, err := SourceActorUnitRoster(next, "actual-managed-neutral")
	if err != nil || len(ids) != 1 || ids[0] != "barbarian-unit-1" {
		t.Fatal("actual late actor physical birth/append missing", ids, err)
	}
	baseline, err := OwnNativeObserverLifecycleBaseline(next, "actual-managed-neutral")
	if err != nil || baseline == nil || baseline.BirthTurn != 9 || baseline.BirthRevision != 42 || baseline.BirthSequence != 71 || len(baseline.UnitIDs) != 1 || baseline.UnitIDs[0] != "barbarian-unit-1" {
		t.Fatal("actual late cohort was absent/backfilled/double-born", baseline, err)
	}
	cursor, err := OwnNativeParticipantCursor(next, "actual-managed-neutral")
	if err != nil || cursor.Genesis.Turn != 9 || cursor.Genesis.Revision != 42 || cursor.Genesis.Sequence != 71 {
		t.Fatal("late source policy birth changed", cursor, err)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("ordinary late birth mutated caller")
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := CanonicalStateJSON(loaded)
	if !bytes.Equal(raw, again) {
		t.Fatal("late native cohort changed on restart")
	}
	runtime := mustNativeBirthRuntime(t, loaded)
	added, err := addBarbarians(&loaded, fmtTile(1, 1), true, runtime)
	if err != nil || !added {
		t.Fatal("actual later ordinary spawn failed", added, err)
	}
	baseline2, err := OwnNativeObserverLifecycleBaseline(loaded, "actual-managed-neutral")
	if err != nil || len(baseline2.UnitIDs) != 1 {
		t.Fatal("later spawn changed original initial cohort", baseline2, err)
	}
	current, err := SourceActorUnitRoster(loaded, "actual-managed-neutral")
	if err != nil || len(current) != 2 {
		t.Fatal("later actual append missing", current, err)
	}
}
func TestNativeLateNeutralMissingPhysicalAuthorityRejectsActualBirthAtomically(t *testing.T) {
	state := nativeLatePhysicalBirthFixture(t)
	state.NativePhysicalOrder = nil
	state.NativeObserverLifecycle = nil
	before, _ := CanonicalStateJSON(state)
	if err := ensureBarbarianActor(&state, mustNativeBirthRuntime(t, state)); err == nil {
		t.Fatal("actual late native participant born without selected physical authority")
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("failed late physical birth published partial actor/genesis/RNG")
	}
}
