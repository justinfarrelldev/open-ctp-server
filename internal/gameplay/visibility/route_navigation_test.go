package visibility

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func routeNavigationState(t *testing.T) engine.State {
	t.Helper()
	r := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 100, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "walker", Domain: engine.DomainLand, Movement: 100, Health: 10, ProductionCost: 100}}, Production: []rules.RuntimeProduction{{ID: "walker", Kind: engine.ProductionUnit, Cost: 100}}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}}, {ID: engine.TerrainOcean, Cost: 100, Domains: []string{engine.DomainSea}}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	fresh := true
	s := engine.State{SchemaVersion: engine.StateSchemaV1, Revision: 1, Rules: engine.RulesPin{Version: r.CompatibilityVersion, ContentHash: hash, Definitions: raw}, Players: []engine.Player{{ID: "a", NationID: "a", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}, {ID: "b", NationID: "b", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}}, Nations: []engine.Nation{{ID: "a"}, {ID: "b"}}, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 1, ActivePlayerOrder: []string{"a", "b"}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Units: []engine.Unit{{ID: "u", TypeID: "walker", OwnerID: "a", TileID: "0,1", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, FirstMove: &fresh, Health: 10, MaxHealth: 10, VisibilityRange: 5}}}
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			terrain := engine.TerrainPlains
			if x == 2 && y == 1 {
				terrain = engine.TerrainOcean
			}
			s.Tiles = append(s.Tiles, engine.Tile{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Terrain: terrain, Open: true})
		}
	}
	return s
}
func TestRouteNavigationReadDoesNotPrepareUnrelatedLegalOrEconomicObservation(t *testing.T) {
	s := routeNavigationState(t)
	before := mustStateJSON(t, s)
	full, err := ProjectContext(context.Background(), s, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(full.LegalActions) == 0 {
		t.Fatal("fixture needs actual unrelated legal work")
	}
	nav, err := ProjectRouteNavigation(context.Background(), s, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(nav.LegalActions) != 0 || len(nav.ActionIntents) != 0 || nav.Research != nil || nav.Diplomacy != nil || nav.Contract != nil || nav.GlobalPollution != nil {
		t.Fatal("narrow navigation query activated unrelated observation/catalog")
	}
	if !reflect.DeepEqual(NewMovementPlanner(full).projection, NewMovementPlanner(nav).projection) {
		t.Fatal("narrow navigation changed authorized planner facts")
	}
	if nav.ViewerPlayerID != "a" || nav.Revision != s.Revision || nav.Turn != s.Phase.Turn || nav.Rules == nil || nav.Rules.ContentHash != s.Rules.ContentHash {
		t.Fatal("navigation lost snapshot binding")
	}
	if !reflect.DeepEqual(before, mustStateJSON(t, s)) {
		t.Fatal("navigation read changed state")
	}
}
