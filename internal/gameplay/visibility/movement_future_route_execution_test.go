package visibility

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type futureRouteNoRNG struct{}

func (futureRouteNoRNG) Next(string, uint64) (uint64, uint64) {
	panic("future route/execution unexpectedly consumed RNG")
}

// Full route is only intent: ordinary retained movement spends100 per real
// round. A source planner must not treat future allowance as current movement,
// and aggregate canonical restart must preserve the exact in-flight order.
func TestFutureAIRouteExecutesOnlyOrdinaryTurnBudgetAcrossCanonicalRestart(t *testing.T) {
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: "land", Movement: 100, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "walker", Domain: "land", Movement: 100, Health: 10}}, Production: []rules.RuntimeProduction{{ID: "walker", Kind: "unit"}}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{"land"}}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	spent := false
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Revision: 1, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 1, ActivePlayerOrder: []string{"a", "b"}}, Players: []engine.Player{{ID: "a", NationID: "a", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "b", NationID: "b", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, Nations: []engine.Nation{{ID: "a"}, {ID: "b"}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Units: []engine.Unit{{ID: "u", TypeID: "walker", OwnerID: "a", TileID: "t-0000", Domain: engine.DomainLand, MaxMovement: 100, Movement: 0, FirstMove: &spent, Health: 10, MaxHealth: 10, VisibilityRange: 4}, {ID: "b", TypeID: "walker", OwnerID: "b", TileID: "other", Domain: engine.DomainLand, MaxMovement: 100, Movement: 100, Health: 10, MaxHealth: 10}}}
	for index := 0; index < 5; index++ {
		state.Tiles = append(state.Tiles, engine.Tile{ID: fmt.Sprintf("t-%04d", index), X: index, Terrain: engine.TerrainPlains, Open: true})
	}
	state.Tiles = append(state.Tiles, engine.Tile{ID: "other", X: 20, Terrain: engine.TerrainPlains, Open: true})
	p, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	path, err := NewMovementPlanner(p).PlanRouteForAI(context.Background(), "u", "t-0004")
	if err != nil || !reflect.DeepEqual(path, []string{"t-0001", "t-0002", "t-0003", "t-0004"}) {
		t.Fatalf("real owned full retained route=%v %v", path, err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("future-route"), RNG: futureRouteNoRNG{}}
	serial := 0
	apply := func(actor, kind string, payload any) {
		serial++
		body, _ := json.Marshal(payload)
		next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("future-%d", serial), ActorPlayerID: actor, Type: kind, Payload: body}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		state = next
	}
	apply("a", engine.CommandSetMovementOrder, map[string]any{"unit_id": "u", "target_x": 4, "target_y": 0})
	var initial engine.Unit
	for _, unit := range state.Units {
		if unit.ID == "u" {
			initial = unit
		}
	}
	if initial.TileID != "t-0000" || initial.Movement != 0 || len(state.MovementOrders) != 1 {
		t.Fatalf("future preview/boundary check: units%+v orders%+v", state.Units, state.MovementOrders)
	}
	for step := 1; step <= 4; step++ {
		actor := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex]
		apply(actor, engine.CommandRoundComplete, map[string]any{})
		canonical, err := engine.CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(canonical)
		if err != nil {
			t.Fatal(err)
		}
		var unit engine.Unit
		for _, candidate := range state.Units {
			if candidate.ID == "u" {
				unit = candidate
			}
		}
		if unit.TileID != fmt.Sprintf("t-%04d", step) || unit.Movement != 0 {
			t.Fatalf("ordinary retained step%d after restart=%+v", step, unit)
		}
	}
	if len(state.MovementOrders) != 0 {
		t.Fatal("completed ordinary retained intent was not cleared")
	}
	if !reflect.DeepEqual(state.RNG, []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}) {
		t.Fatal("future planning/ordinary movement introduced RNG consumption")
	}
}
