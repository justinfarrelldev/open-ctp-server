package ai

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestObservedForcesFromRealProjectorIgnoreHiddenLiveChanges(t *testing.T) {
	// Production viewer projector -> public force producer. Changing enemy live HP,
	// private attack and an undetected army must not change observer estimates.
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: "ctp2-supported-v2", ContentHash: strings.Repeat("a", 64)}, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 1, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}, {Domain: engine.RNGDomainAI}}, Tiles: []engine.Tile{{ID: "home", X: 0, Y: 0, Terrain: engine.TerrainPlains, Open: true}, {ID: "seen", X: 1, Y: 0, Terrain: engine.TerrainPlains, Open: true}, {ID: "hidden", X: 20, Y: 0, Terrain: engine.TerrainPlains, Open: true}}, Units: []engine.Unit{
		{ID: "own-unit", TypeID: "type", OwnerID: "own", TileID: "home", Domain: engine.DomainLand, Movement: 1, Attack: 5, Defense: 5, Strength: 10, Armor: 1, Firepower: 1, Health: 10, MaxHealth: 10},
		{ID: "seen-enemy", TypeID: "type", OwnerID: "enemy", TileID: "seen", Domain: engine.DomainLand, Movement: 1, Attack: 5, Defense: 5, Strength: 10, Armor: 1, Firepower: 1, Health: 10, MaxHealth: 10},
		{ID: "hidden-enemy", TypeID: "type", OwnerID: "enemy", TileID: "hidden", Domain: engine.DomainLand, Movement: 1, Attack: 5, Defense: 5, Strength: 10, Armor: 1, Firepower: 1, Health: 10, MaxHealth: 10},
	}}
	publicRules := &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{{ID: "type", Attack: 5, Health: 10, Firepower: 1, ProductionCost: 20}}}
	project := func() ObservedForceSnapshot {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		p.Rules = publicRules
		snapshot, err := ObserveAnalysisForces(context.Background(), p, 1)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	first := project()
	if len(first.Forces) != 2 {
		t.Fatalf("hidden unit entered projection: %+v", first.Forces)
	}
	state.Units[1].Health = 1
	state.Units[1].Attack = 999
	state.Units[2].Health = 1
	state.Units[2].Attack = 1000
	second := project()
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("hidden live state changed observed strengths: first=%+v second=%+v", first, second)
	}
}
