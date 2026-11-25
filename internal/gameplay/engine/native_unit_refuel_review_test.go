package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strings"
	"testing"
)

func nativeRefuelCurrentEffectFixture(t *testing.T) State {
	t.Helper()
	state := nativeNuclearState(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.Movement.Terrains = append(runtime.Movement.Terrains, rules.RuntimeTerrain{ID: "TERRAIN_OCEAN", Cost: 100, Domains: []string{DomainAir, DomainSea}})
	runtime.TerrainImprovements = []rules.RuntimeTerrainImprovementDefinition{{ID: "AIRFIELD", BuildTurns: 1, PublicWorksCost: 1, Airport: true}}
	runtime.NativePublicWorks = &rules.RuntimeNativePublicWorks{Version: rules.NativePublicWorksVersion, SourceHash: strings.Repeat("a", 64), Records: []rules.NativePublicWorksRecord{{ID: "AIRFIELD", Class: 512, CantBuildOn: []string{}, CanSee: []string{}, Flags: []string{}, Effects: []rules.NativePublicWorksEffect{{Terrains: []string{TerrainPlains}, Cost: 1, Turns: 1, Flags: []string{"Airport"}, ObsoleteAdvances: []string{}}}}}}
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = definitions, hash
	state.Units[0].Fuel = 100
	state.Tiles[1].Terrain = "TERRAIN_OCEAN"
	state.Overlays = []TileOverlay{{ID: "airfield", TileID: "t1", Kind: "improvement", OwnerID: "player-a", ImprovementID: "AIRFIELD", Airport: true}}
	return state
}

func TestNativeUnitFuelSelectedUnknownCannotDebitBeforeRemovalAdmission(t *testing.T) {
	state := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &state, "fuel-guard", "player-a", state.Tiles[0].ID, 0)
	unit, _ := ownedUnit(&state, "player-a", "fuel-guard")
	unit.Movement, unit.Fuel, unit.MaxFuel = 300, 100, 300
	unit.Effects = []Effect{{Kind: EffectNoFuelThenCrash}}
	state.NativePhysicalOrder = nil
	if _, err := deductNativeUnitMoveCost(&state, unit.ID, 100, 100); err != ErrNativePhysicalOrderUnknown {
		t.Fatal("selected unknown authority admitted fuel callback", err)
	}
	if unit.Movement != 300 || unit.Fuel != 100 || len(state.Units) != 1 {
		t.Fatal("unknown physical authority debited before removal admission")
	}
}

func TestNativeRefuelMissingSourceIsUnknownAndDoesNotCommit(t *testing.T) {
	state := nativeRefuelCurrentEffectFixture(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.NativePublicWorks = nil
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = definitions, hash
	state.Tiles[1].Terrain = TerrainPlains
	before, _ := CanonicalStateJSON(state)
	_, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "unknown-refuel", ActorPlayerID: "player-a", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"weapon","path":["t1"]}`)}, state.Rules, fixtureSources())
	after, _ := CanonicalStateJSON(state)
	if err == nil || len(events) != 0 || !bytes.Equal(before, after) {
		t.Fatal("missing current native effects became a committed fuel outcome", err)
	}
	// Intent preparation cannot certify the missing refuel branch, but it need
	// not require irrelevant refuel knowledge when current fuel covers approach.
	prepared, err := PrepareNativeNuclearAttack(context.Background(), state, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := prepared.Check(context.Background(), nativeNuclearRequest()); err == nil {
		t.Fatal("unknown refuel branch became a promised flight")
	}
	state.Units[0].Fuel = 300
	if err := PreflightNativeNuclearAttack(context.Background(), state, "player-a", nativeNuclearRequest()); err != nil {
		t.Fatal("irrelevant unknown refuel blocked adequately fuelled approach", err)
	}
}

func TestNativeRefuelCurrentEffectCanGrantAirportEvenIfOldSnapshotCannot(t *testing.T) {
	state := nativeRefuelCurrentEffectFixture(t)
	state.Tiles[1].Terrain = TerrainPlains
	state.Overlays[0].Airport = false
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "real-current-refuel", ActorPlayerID: "player-a", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"weapon","path":["t1"]}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	unit, known := unitByID(next, "weapon")
	if !known || unit.Fuel != unit.MaxFuel || unit.Movement != 200 {
		t.Fatal("actual current native airport was replaced with stale snapshot", unit)
	}
}

func TestNativeRefuelUsesCurrentTerrainEffectNotStaleAirportSnapshot(t *testing.T) {
	state := nativeRefuelCurrentEffectFixture(t)
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "current-refuel", ActorPlayerID: "player-a", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"weapon","path":["t1"]}`)}, state.Rules, Sources{Clock: fixedClock{}, IDs: &sequenceIDs{}, RNG: deterministicRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, survived := unitByID(next, "weapon"); survived {
		t.Fatal("stale airport flag granted refuel after current terrain lost source Airport effect")
	}
}
