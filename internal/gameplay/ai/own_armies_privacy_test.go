package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedResourcesFromRealProjectorIgnoreHiddenForeignLiveState(t *testing.T) {
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: "land", Movement: 1, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "type", Domain: "land", Movement: 1, Mobility: &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand, Sizes: rules.NativeSizeSmall}, Attack: 5, Defense: 5, Health: 10, Firepower: 1, ProductionCost: 20, MaxFuel: 1000, Effects: []rules.RuntimeStarterEffect{{Kind: engine.EffectNoFuelThenCrash}}, OriginalClass: &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true, CanCaptureCity: true}}}, Production: []rules.RuntimeProduction{{ID: "type", Kind: "unit"}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	unit := func(id, owner, tile string) engine.Unit {
		return engine.Unit{ID: id, TypeID: "type", OwnerID: owner, TileID: tile, Domain: engine.DomainLand, Movement: 1, Attack: 5, Defense: 5, Health: 10, MaxHealth: 10, Firepower: 1, VisibilityRange: 1, Fuel: 700, MaxFuel: 1000}
	}
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}, {Domain: engine.RNGDomainAI}}, Tiles: []engine.Tile{{ID: "home", X: 0, Terrain: engine.TerrainPlains, Open: true}, {ID: "seen", X: 1, Terrain: engine.TerrainPlains, Open: true}, {ID: "hidden", X: 20, Terrain: engine.TerrainPlains, Open: true}}, Units: []engine.Unit{unit("own-unit", "own", "home"), unit("visible-enemy", "enemy", "seen"), unit("hidden-enemy", "enemy", "hidden")}}
	project := func() OwnedResourceObservation {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := ObserveOwnedResources(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := project()
	if len(before.Armies.Agents) != 1 || before.Armies.Agents[0].Agent.Strength.Attack != 50 || len(before.Fuel.Armies) != 1 || before.Fuel.Armies[0].Remaining == nil || *before.Fuel.Armies[0].Remaining != 700 || *before.Fuel.Armies[0].ToHalf != 200 || !before.Fuel.Armies[0].Limited.Known || !before.Fuel.Armies[0].Limited.Value {
		t.Fatalf("real own actor stats=%+v", before)
	}
	if len(before.Capabilities) != 1 || !before.Capabilities[0].MovementKnown || before.Capabilities[0].Movement != rules.NativeMoveLand || !before.Capabilities[0].LandOrMountain.Value || before.Capabilities[0].Air.Value {
		t.Fatal("real own public native mobility did not reach certified bid resource predicates")
	}
	state.Units[1].Fuel = 1
	state.Units[1].MaxFuel = 2000
	state.Units[2].Fuel = 0
	state.Units[2].MaxFuel = 3000
	state.Units[1].Health = 1
	state.Units[1].Attack = 999
	state.Units[2].Health = 1
	state.Units[2].Attack = 1000
	state.Units = append(state.Units, unit("another-hidden", "enemy", "hidden"))
	after := project()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("hidden/foreign private statistics or roster changed own scheduler agents")
	}
	p, err := visibility.Project(state, "own")
	if err != nil {
		t.Fatal(err)
	}
	p.Rules.Units[0].OriginalClass.VisionStandard = false
	p.Rules.Units[0].Mobility.Movement = rules.NativeMoveAir
	again := project()
	if !reflect.DeepEqual(before, again) {
		t.Fatal("caller profile mutation corrupted another owner snapshot/rules cache")
	}
}
