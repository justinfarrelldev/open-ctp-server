package ai

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedRefuelMissionOrdinaryMultiRoundPrefixesRestartAndPhysicalRefill(t *testing.T) {
	fixture := ownedRefuelFixture()
	definition := fixture.Projection.Rules.Units[0]
	definition.Movement = 100
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainAir, Movement: 100, Health: 10, MaxFuel: 500}, Units: []rules.RuntimeUnitDefinition{definition}, Production: []rules.RuntimeProduction{{ID: definition.ID, Kind: "unit"}}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainAir}}}}, TerrainImprovements: []rules.RuntimeTerrainImprovementDefinition{{ID: "AIRPORT", Airport: true}}, CityTerritory: &rules.RuntimeCityTerritory{Version: rules.CityTerritoryVersion, BorderIntRadius: 1, BorderSquaredRadius: 1, Sizes: []rules.RuntimeCityInfluenceSize{{ID: "SIZE_SMALL", Population: 2147483647, IntRadius: 2, SquaredRadius: 4}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	spent := false
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Revision: 1, EventSequence: 1, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, Nations: []engine.Nation{{ID: "own"}, {ID: "enemy"}}, AIControl: &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: hash, CatalogHash: strings.Repeat("b", 64)}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Overlays: []engine.TileOverlay{{ID: "airport", OwnerID: "own", TileID: "t2", Kind: "improvement", ImprovementID: "AIRPORT", Airport: true}}, Units: []engine.Unit{{ID: "a", TypeID: definition.ID, OwnerID: "own", TileID: "t0", Domain: engine.DomainAir, Movement: 100, MaxMovement: 100, FirstMove: &spent, Health: 10, MaxHealth: 10, VisibilityRange: 3, Fuel: 300, MaxFuel: 500}, {ID: "enemy", TypeID: definition.ID, OwnerID: "enemy", TileID: "other", Domain: engine.DomainAir, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10}}}
	for index, id := range []string{"t0", "t1", "t2"} {
		state.Tiles = append(state.Tiles, engine.Tile{ID: id, X: index, Terrain: engine.TerrainPlains, Open: true})
	}
	state.Tiles = append(state.Tiles, engine.Tile{ID: "other", X: 20, Terrain: engine.TerrainPlains, Open: true})
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("refuel"), RNG: noSettlementCheckpointRNG{}}
	input := func() ControllerInput {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		in := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: hash, CatalogHash: strings.Repeat("b", 64), Projection: p, EventSequence: state.EventSequence}
		for index := range state.AIControl.Players {
			if state.AIControl.Players[index].PlayerID == "own" {
				in.Work = &state.AIControl.Players[index]
			}
		}
		return in
	}
	apply := func(command engine.Command) {
		next, _, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		canonical, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(canonical)
		if err != nil {
			t.Fatal(err)
		}
	}
	begin, err := BeginOwnedRefuelMission(context.Background(), input(), "refuel-1", "unit:a")
	if err != nil || !begin.Known || begin.Mission == nil {
		t.Fatalf("real source refuel mission=%+v %v", begin, err)
	}
	mission := begin.Mission
	for index := 0; index < 2; index++ {
		in := input()
		if index > 0 {
			mission, err = OwnedRefuelFromWork(context.Background(), in)
			if err != nil || mission == nil {
				t.Fatal("multi-round source mission lost on canonical restart")
			}
		}
		step, err := NextOwnedRefuelCommand(context.Background(), in, *mission)
		if err != nil || step.Command == nil || step.Command.Type != engine.CommandMoveUnit {
			t.Fatalf("real source prefix%d=%+v %v units=%+v sites=%+v tiles=%+v", index, step, err, in.Projection.Units, in.Projection.Installations, in.Projection.Tiles)
		}
		var transition *engine.AIWorkTransition
		if index == 0 {
			batch, err := NewControllerWorkBatch(context.Background(), in)
			if err != nil {
				t.Fatal(err)
			}
			world := in.Projection.World
			base := SettlementMemory{Version: SettlementMemoryVersion, Bounds: retail.EmpireBoundsCheckpoint{Version: retail.EmpireBoundsVersion}, Identity: in.Identity(), Grid: retail.AnalysisGridConfig{Width: world.Width, Height: world.Height, Resolution: 1, WrapX: world.WrapX, WrapY: world.WrapY}, OriginX: world.MinX, OriginY: world.MinY, LastRevision: in.Projection.Revision, LastTurn: in.Projection.Turn}
			history, err := BeginSettlementCityHistory(context.Background(), in, base)
			if err != nil {
				t.Fatal(err)
			}
			historyWork, err := PrepareSettlementHistoryCheckpoint(context.Background(), batch.Input(), history)
			if err != nil {
				t.Fatal(err)
			}
			if err := batch.Append(context.Background(), historyWork); err != nil {
				t.Fatal(err)
			}
			refuelWork, err := PrepareOwnedRefuelCheckpoint(context.Background(), batch.Input(), mission)
			if err != nil {
				t.Fatal(err)
			}
			if err := batch.Append(context.Background(), refuelWork); err != nil {
				t.Fatal(err)
			}
			transition, err = batch.Checkpoint(context.Background())
			if err != nil || transition.Next.Sequence != 1 {
				t.Fatal("baseline + source task consumed more than one ordinary work CAS")
			}
		} else {
			transition, err = PrepareOwnedRefuelCheckpoint(context.Background(), in, mission)
			if err != nil {
				t.Fatal(err)
			}
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("refuel-prefix-%d", index), ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: transition}
		if index == 0 {
			bad := command
			bad.Payload = []byte(`{"unit_id":"a","path":["other"]}`)
			if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil || len(state.AIControl.Players) != 0 {
				t.Fatal("rejected ordinary path committed refuel mission")
			}
		}
		apply(command)
		for _, unit := range state.Units {
			if unit.ID == "a" && (unit.TileID != fmt.Sprintf("t%d", index+1) || unit.Movement != 0 || unit.Fuel != 300-100*(index+1)) {
				t.Fatalf("ordinary refuel prefix granted budget/fuel: %+v", unit)
			}
		}
		if _, _, _, err := engine.Apply(state, command, state.Rules, sources); err == nil {
			t.Fatal("stale source refuel work CAS applied twice")
		}
		if index == 0 {
			in = input()
			blocked, err := NextOwnedRefuelCommand(context.Background(), in, *mission)
			if err != nil || !blocked.Known || blocked.Status != retail.TaskAlreadyMoved || blocked.Command != nil {
				t.Fatal("canonical restart granted another same-round refuel move")
			}
			transition, err := PrepareOwnedRefuelCheckpoint(context.Background(), in, mission)
			if err != nil {
				t.Fatal(err)
			}
			apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "refuel-wait-pass", ActorPlayerID: "own", Type: engine.CommandRoundComplete, Payload: []byte(`{}`), AI: transition})
			apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "enemy-source-pass", ActorPlayerID: "enemy", Type: engine.CommandRoundComplete, Payload: []byte(`{}`)})
		}
	}
	in := input()
	mission, err = OwnedRefuelFromWork(context.Background(), in)
	if err != nil || mission == nil {
		t.Fatal(err)
	}
	complete, err := NextOwnedRefuelCommand(context.Background(), in, *mission)
	if err != nil || !complete.Known || complete.Status != retail.TaskComplete || complete.Command != nil {
		t.Fatal("actual owned airport arrival did not complete source task")
	}
	transition, err := PrepareOwnedRefuelCheckpoint(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "refuel-terminal-pass", ActorPlayerID: "own", Type: engine.CommandRoundComplete, Payload: []byte(`{}`), AI: transition})
	if mission, err := OwnedRefuelFromWork(context.Background(), input()); err != nil || mission != nil {
		t.Fatal("ordinary source pass did not clear completed refuel mission")
	}
	if baseline, err := SettlementHistoryFromWork(context.Background(), input()); err != nil || baseline == nil || baseline.State.LastRevision != 1 || baseline.Cursor.Sequence != 1 {
		t.Fatal("batched immutable settlement baseline disappeared or falsely advanced during refuel execution")
	}
	for _, unit := range state.Units {
		if unit.ID == "a" && (unit.TileID != "t2" || unit.Fuel != 500) {
			t.Fatal("actual ordinary round did not physically refill aircraft at owned airport")
		}
	}
}
