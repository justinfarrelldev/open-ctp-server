package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestObservedRefuelFromRealPinnedProjectorIgnoresVisibleAndHiddenForeignCarriers(t *testing.T) {
	fixture := refuelProjectionFixture()
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: "air", Movement: 800, Health: 10, MaxFuel: 2000}, Units: fixture.Rules.Units, Production: []rules.RuntimeProduction{{ID: "plane", Kind: "unit"}, {ID: "carrier", Kind: "unit"}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	plane := engine.Unit{ID: "plane", TypeID: "plane", OwnerID: "own", TileID: "home", Domain: engine.DomainAir, Movement: 800, MaxMovement: 800, Health: 10, MaxHealth: 10, Firepower: 1, Fuel: 2000, MaxFuel: 2000, VisibilityRange: 1, Effects: []engine.Effect{{Kind: engine.EffectNoFuelThenCrash}}}
	carrier := func(id, owner, tile string) engine.Unit {
		return engine.Unit{ID: id, TypeID: "carrier", OwnerID: owner, TileID: tile, Domain: engine.DomainSea, Movement: 400, MaxMovement: 400, Health: 10, MaxHealth: 10, Firepower: 1, CargoCapacity: 2, CargoClasses: []string{"SmallAir", "MedAir"}, VisibilityRange: 1}
	}
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Revision: 1, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own", "foreign"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "foreign", NationID: "foreign", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Units: []engine.Unit{plane, carrier("own-carrier", "own", "near-target"), carrier("visible-foreign", "foreign", "query"), carrier("hidden-foreign", "foreign", "city")}}
	for _, tile := range fixture.Tiles {
		state.Tiles = append(state.Tiles, engine.Tile{ID: tile.ID, X: tile.X, Y: tile.Y, Terrain: engine.TerrainPlains, Open: true})
	}
	project := func() RefuelSelection {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		planner, err := NewObservedRefuelPlanner(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		result, err := planner.Find(context.Background(), "unit:plane", 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := project()
	if !before.Known || before.Destination == nil || before.Destination.Kind != RefuelCarrier || before.Destination.ID != "unit:own-carrier" || before.Destination.Distance != 1 {
		t.Fatalf("real own refuel destination=%+v", before)
	}
	state.Units[2].CargoCapacity = 999
	state.Units[2].Health = 1
	state.Units[3].CargoCapacity = 999
	state.Units[3].Health = 1
	state.Units = append(state.Units, carrier("other-hidden", "foreign", "city"))
	after := project()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("foreign current private carrier state/roster changed prepared own refuel result/work")
	}
}
