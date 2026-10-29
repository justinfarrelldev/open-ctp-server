package ai

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedRouteCommandUsesOrdinaryAtomicWorkAndExactArmyFuelAcrossRestart(t *testing.T) {
	fixture := ownedRouteFixture()
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainAir, Movement: 300, Health: 10, MaxFuel: 500}, Units: fixture.Rules.Units, Production: []rules.RuntimeProduction{{ID: "A", Kind: "unit"}, {ID: "B", Kind: "unit"}}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainAir, engine.DomainLand}}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	spent := false
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Revision: 1, EventSequence: 1, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, Nations: []engine.Nation{{ID: "own"}, {ID: "enemy"}}, AIControl: &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: hash, CatalogHash: strings.Repeat("b", 64)}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Armies: []engine.Army{{ID: "stack", OwnerID: "own", UnitIDs: []string{"a", "b"}}}}
	for index, id := range []string{"t0", "t1", "t2", "t3"} {
		state.Tiles = append(state.Tiles, engine.Tile{ID: id, X: index, Terrain: engine.TerrainPlains, Open: true})
	}
	state.Tiles = append(state.Tiles, engine.Tile{ID: "other", X: 20, Terrain: engine.TerrainPlains, Open: true})
	for _, unit := range fixture.Units {
		state.Units = append(state.Units, engine.Unit{ID: unit.ID, TypeID: unit.TypeID, OwnerID: "own", ArmyID: "stack", TileID: "t0", Domain: engine.DomainAir, Movement: 100, MaxMovement: 300, FirstMove: &spent, Health: 10, MaxHealth: 10, Firepower: 1, VisibilityRange: 3, Fuel: 400, MaxFuel: 500})
	}
	state.Units = append(state.Units, engine.Unit{ID: "enemy", TypeID: "A", OwnerID: "enemy", TileID: "other", Domain: engine.DomainAir, Movement: 300, MaxMovement: 300, Health: 10, MaxHealth: 10})
	projection, err := visibility.Project(state, "own")
	if err != nil {
		t.Fatal(err)
	}
	planner, err := NewOwnedRoutePlanner(context.Background(), projection)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := planner.Plan(context.Background(), "army:stack", "t3")
	if err != nil || decision.Command == nil {
		t.Fatalf("real ordinary source move plan=%+v %v", decision, err)
	}
	nextWork, err := engine.NewAIPlayerWork("own", 12, 1, []byte(`{"cursor":1,"schema":"ctp2-2003-ai-controller-v1","source_task":"movement"}`))
	if err != nil {
		t.Fatal(err)
	}
	transition := &engine.AIWorkTransition{Next: nextWork}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "owned-route", ActorPlayerID: "own", Type: decision.Command.Type, Payload: decision.Command.Payload, AI: transition}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("owned-route"), RNG: noSettlementCheckpointRNG{}}
	rejected := command
	rejected.Payload = []byte(`{"unit_id":"a","path":["absent"]}`)
	if _, _, _, err := engine.Apply(state, rejected, state.Rules, sources); err == nil || len(state.AIControl.Players) != 0 {
		t.Fatal("rejected actual path committed private task progress")
	}
	next, _, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.AIControl.Players) != 1 || next.AIControl.Players[0].ContentHash != nextWork.ContentHash {
		t.Fatal("ordinary army movement did not atomically couple work")
	}
	for _, unit := range next.Units {
		if unit.OwnerID == "own" && (unit.TileID != "t1" || unit.Movement != 0 || unit.Fuel != 300) {
			t.Fatalf("actual per-member movement/fuel differed from prefix: %+v", unit)
		}
	}
	for _, unit := range state.Units {
		if unit.OwnerID == "own" && (unit.TileID != "t0" || unit.Movement != 100 || unit.Fuel != 400) {
			t.Fatal("caller canonical state was mutated")
		}
	}
	canonical, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := engine.DecodeCanonicalStateJSON(canonical)
	if err != nil {
		t.Fatal(err)
	}
	projection, err = visibility.Project(restored, "own")
	if err != nil {
		t.Fatal(err)
	}
	planner, err = NewOwnedRoutePlanner(context.Background(), projection)
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := planner.Plan(context.Background(), "army:stack", "t3")
	if err != nil || !blocked.Known || blocked.Status != retail.TaskAlreadyMoved || blocked.Command != nil {
		t.Fatalf("restart granted another movement prefix: %+v %v", blocked, err)
	}
	if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
		t.Fatal("stale private source command CAS applied twice")
	}
}
