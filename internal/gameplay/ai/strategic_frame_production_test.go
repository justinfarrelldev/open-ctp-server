package ai

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func strategicProductionProgram(t *testing.T) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["personalities.txt"] = []byte("ZERO {} LEADER {Discovery:Military Exploration:Minimal}")
	files["strategies.txt"] = []byte("STRATEGY_BARBARIAN {} STRATEGY_MILITARIST_DEFAULT {MinSettleDistance 4} STRATEGY_DEFENSE_NONE {} STRATEGY_ISLAND_NATION {MinSettleDistance 3} STRATEGY_EXPLORE_NEAR {} STRATEGY_SETTLE_COMPACT {MinSettleDistance 5}")
	c, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(c)
	if err != nil {
		t.Fatal(err)
	}
	return program
}
func strategicProductionState(t *testing.T) engine.State {
	t.Helper()
	rt := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Family: "retail", WarHistoryVersion: rules.OriginalWarHistoryVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 100, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "U", Domain: engine.DomainLand, Movement: 100, Attack: 1, Health: 10, Firepower: 1}}, Production: []rules.RuntimeProduction{{ID: "U", Kind: "unit"}}, Movement: rules.RuntimeMovement{Configured: true, OpenAccess: true, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}}, {ID: engine.TerrainOcean, Cost: 100, Domains: []string{engine.DomainSea}}}}, TerrainImprovements: []rules.RuntimeTerrainImprovementDefinition{{ID: "T", BuildTurns: 1, PublicWorksCost: 2}}, NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: engine.TerrainPlains, Movement: rules.NativeMoveLand}, {ID: engine.TerrainOcean, Movement: rules.NativeMoveSea}}, Improvements: []rules.NativeConnectivityImprovement{{ID: "T", AddsLand: true, CanalTunnel: true}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	return engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 76, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, Nations: []engine.Nation{{ID: "own", PublicWorks: 3}, {ID: "enemy"}}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}, {Domain: engine.RNGDomainAI}}, Tiles: []engine.Tile{{ID: "a", X: 0, Terrain: engine.TerrainPlains, Open: true, OwnerID: "own"}, {ID: "t", X: 1, Terrain: engine.TerrainOcean, Open: true, OwnerID: "own"}, {ID: "b", X: 2, Terrain: engine.TerrainPlains, Open: true}, {ID: "hidden", X: 20, Terrain: engine.TerrainPlains, Open: true}}, Cities: []engine.City{{ID: "home", TileID: "a", OwnerID: "own", Population: 1, Happiness: 100}}, Units: []engine.Unit{{ID: "own-u", OwnerID: "own", TypeID: "U", TileID: "a", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Attack: 1, Defense: 1, Health: 10, MaxHealth: 10}, {ID: "visible-enemy", OwnerID: "enemy", TypeID: "U", TileID: "b", Domain: engine.DomainLand, Movement: 100, Attack: 1, Defense: 1, Health: 10, MaxHealth: 10}, {ID: "hidden-enemy", OwnerID: "enemy", TypeID: "U", TileID: "hidden", Domain: engine.DomainLand, Movement: 100, Attack: 1, Defense: 1, Health: 10, MaxHealth: 10}}}
}
func strategicProductionInput(t *testing.T, state engine.State, program *rules.OriginalAIProgram) ControllerInput {
	t.Helper()
	p, err := visibility.Project(state, "own")
	if err != nil {
		t.Fatal(err)
	}
	return ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: state.Rules.ContentHash, CatalogHash: program.ContentHash(), Projection: p, EventSequence: state.EventSequence}
}

// Actual canonical source profile -> ordinary paid construction -> completion /
// canonical restart -> authorized public tile facts -> native source topology.
func TestStrategicProductionOrdinaryTunnelCompletionRestartAndHiddenNoninterference(t *testing.T) {
	ctx := context.Background()
	state := strategicProductionState(t)
	program := strategicProductionProgram(t)
	input := strategicProductionInput(t, state, program)
	first, err := ObserveStrategicFrame(ctx, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Empire.PopulationKnown || first.Empire.Population != 1 || (first.Facts.AverageSettledContinentSize == nil || *first.Facts.AverageSettledContinentSize != 1) {
		t.Fatal("bounded own island must remain known despite unexplored far end", first.Facts)
	}
	policy, known, err := ComposeObservedStrategicPolicy(ctx, input, program, "LEADER", nil)
	if err != nil || !known || policy.Selection.Incomplete {
		t.Fatal("actual source-complete strategic predicates did not select policy", err)
	}
	if spacing, known := policy.Strategy.Scalar("MinSettleDistance"); !known || spacing != "5" {
		t.Fatal("actual produced facts did not reach source compact strategy spacing5")
	}
	state.Units[1].Attack = 9999
	state.Units[1].Health = 1
	state.Units[2].Attack = 9999
	state.Units[2].Health = 1
	state.Nations[1].Gold = 900000
	state.Overlays = []engine.TileOverlay{{ID: "hidden-tunnel", TileID: "hidden", OwnerID: "enemy", Kind: "improvement", ImprovementID: "T", NativeConnectivity: &rules.NativeConnectivityImprovement{ID: "T", AddsLand: true, CanalTunnel: true}}}
	second, err := ObserveStrategicFrame(ctx, strategicProductionInput(t, state, program), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("foreign hidden live fields changed strategic frame")
	}
	state.Overlays = nil // private canary is not part of subsequent ordinary construction fixture
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("strategic-tunnel"), RNG: noSettlementCheckpointRNG{}}
	apply := func(id, actor, kind string, payload []byte) {
		t.Helper()
		next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: id, ActorPlayerID: actor, Type: kind, Payload: payload}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	apply("build-tunnel", "own", engine.CommandBuildImprovement, []byte(`{"tile_id":"t","improvement_id":"T"}`))
	ownPW := -1
	for _, nation := range state.Nations {
		if nation.ID == "own" {
			ownPW = nation.PublicWorks
		}
	}
	if ownPW != 1 || len(state.Overlays) != 1 {
		t.Fatal("ordinary tunnel did not pay2")
	}
	// Public projection before completion cannot use future bridge.
	p := strategicProductionInput(t, state, program).Projection
	for _, tile := range p.Tiles {
		if tile.ID == "t" && (tile.NativeConnectivity == nil || tile.NativeConnectivity.CanalTunnel) {
			t.Fatal("pending work became completed bridge")
		}
	}
	apply("own-end", "own", engine.CommandRoundComplete, []byte(`{}`))
	apply("enemy-end", "enemy", engine.CommandRoundComplete, []byte(`{}`))
	if len(state.Overlays) != 1 || state.Overlays[0].Remaining != 0 {
		t.Fatal("ordinary completed tunnel disappeared")
	}
	p = strategicProductionInput(t, state, program).Projection
	g, err := ObserveStrategicGeography(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	a, ak := g.Continent(0, 0)
	b, bk := g.Continent(2, 0)
	tun, tk := g.Continent(1, 0)
	if !ak || !bk || !tk || !a.Land || a.ID != b.ID || a.Size != 2 || tun.Land {
		t.Fatalf("actual completed/restarted topology %+v %+v %+v", a, b, tun)
	}
}
