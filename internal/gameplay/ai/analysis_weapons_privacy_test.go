package ai

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestObservedWeaponsRealProjectorIgnoresHiddenArsenalAndForeignLiveEffects(t *testing.T) {
	unit := func(id, owner, tile string) engine.Unit {
		return engine.Unit{ID: id, TypeID: "plain", OwnerID: owner, TileID: tile, Domain: engine.DomainLand, Movement: 1, Attack: 5, Defense: 5, Strength: 10, Armor: 1, Firepower: 1, Health: 10, MaxHealth: 10}
	}
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: "ctp2-supported-v2", ContentHash: strings.Repeat("a", 64)}, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 1, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}, {Domain: engine.RNGDomainAI}}, Tiles: []engine.Tile{{ID: "home", X: 0, Terrain: engine.TerrainPlains, Open: true}, {ID: "seen", X: 1, Terrain: engine.TerrainPlains, Open: true}, {ID: "hidden", X: 20, Terrain: engine.TerrainPlains, Open: true}}, Units: []engine.Unit{unit("own-unit", "own", "home"), unit("seen-enemy", "enemy", "seen"), unit("hidden-enemy", "enemy", "hidden")}}
	publicRules := &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{{ID: "plain"}, {ID: "nuclear", Effects: []rules.RuntimeStarterEffect{{Kind: engine.EffectNuclearAttack}}}}}
	project := func() []retail.AnalysisWeapons {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		p.Rules = publicRules
		stocks, err := ObserveWeapons(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		return stocks
	}
	before := project()
	state.Units[1].Effects = []engine.Effect{{ID: "private-live-weapon", Kind: engine.EffectNuclearAttack}}
	state.Units[2].TypeID = "nuclear"
	state.Units = append(state.Units, unit("second-hidden", "enemy", "hidden"))
	state.Units[3].TypeID = "nuclear"
	after := project()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("hidden nuclear arsenal/private foreign effects changed observer intelligence")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveWeapons(ctx, visibility.Projection{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled observation=%v", err)
	}
	if _, err := ObserveWeapons(nil, visibility.Projection{}); err == nil {
		t.Fatal("nil observation context accepted")
	}
}
