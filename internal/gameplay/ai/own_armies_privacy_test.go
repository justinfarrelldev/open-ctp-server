package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedArmiesFromRealProjectorIgnoreHiddenForeignLiveState(t *testing.T) {
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: "land", Movement: 1, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "type", Domain: "land", Movement: 1, Attack: 5, Defense: 5, Health: 10, Firepower: 1, ProductionCost: 20, OriginalClass: &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true, CanCaptureCity: true}}}, Production: []rules.RuntimeProduction{{ID: "type", Kind: "unit"}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	unit := func(id, owner, tile string) engine.Unit {
		return engine.Unit{ID: id, TypeID: "type", OwnerID: owner, TileID: tile, Domain: engine.DomainLand, Movement: 1, Attack: 5, Defense: 5, Health: 10, MaxHealth: 10, Firepower: 1, VisibilityRange: 1}
	}
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}, {Domain: engine.RNGDomainAI}}, Tiles: []engine.Tile{{ID: "home", X: 0, Terrain: engine.TerrainPlains, Open: true}, {ID: "seen", X: 1, Terrain: engine.TerrainPlains, Open: true}, {ID: "hidden", X: 20, Terrain: engine.TerrainPlains, Open: true}}, Units: []engine.Unit{unit("own-unit", "own", "home"), unit("visible-enemy", "enemy", "seen"), unit("hidden-enemy", "enemy", "hidden")}}
	project := func() OwnedArmyObservation {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := ObserveOwnedArmies(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := project()
	if len(before.Agents) != 1 || before.Agents[0].Agent.Strength.Attack != 50 {
		t.Fatalf("real own actor stats=%+v", before)
	}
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
	again := project()
	if !reflect.DeepEqual(before, again) {
		t.Fatal("caller profile mutation corrupted another owner snapshot/rules cache")
	}
}
