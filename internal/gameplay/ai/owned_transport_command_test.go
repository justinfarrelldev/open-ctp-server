package ai

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func ownedCarrierTaskState(t *testing.T) engine.State {
	t.Helper()
	fixture := ownedTransportFixture()
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainAir, Movement: 800, Health: 10}, Units: fixture.Projection.Rules.Units, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainAir, engine.DomainSea}}}}}
	for index := range runtime.Units {
		unit := &runtime.Units[index]
		switch unit.ID {
		case "medium":
			unit.Size = "Medium"
		case "plane":
			unit.Size = "Small"
		default:
			unit.Size = "Large"
		}
		if unit.TransportCapacity > 0 {
			unit.CargoClasses = []string{"SmallAir"}
			if unit.ID == "carrier" {
				unit.CargoClasses = append(unit.CargoClasses, "MedAir")
			}
		}
		runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: unit.ID, Kind: "unit"})
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}, Revision: 1, EventSequence: 1, Phase: engine.PhaseState{Mode: "sequential", ModeVersion: "turn-policy-v1", Turn: 12, ActivePlayerOrder: []string{"own", "enemy"}}, Players: []engine.Player{{ID: "own", NationID: "own", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}, {ID: "enemy", NationID: "enemy", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}, Nations: []engine.Nation{{ID: "own"}, {ID: "enemy"}}, AIControl: &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: hash, CatalogHash: fixture.CatalogHash}, RNG: []engine.RNGDomainState{{Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}}, Tiles: []engine.Tile{{ID: "home", Terrain: engine.TerrainPlains, Open: true}, {ID: "other", X: 20, Terrain: engine.TerrainPlains, Open: true}}, Armies: []engine.Army{{ID: "flight", OwnerID: "own", UnitIDs: []string{"medium", "small"}}, {ID: "deck", OwnerID: "own", UnitIDs: []string{"flex", "small-deck"}}}}
	for _, projected := range fixture.Projection.Units {
		var definition rules.RuntimeUnitDefinition
		for _, unit := range runtime.Units {
			if unit.ID == projected.TypeID {
				definition = unit
			}
		}
		state.Units = append(state.Units, engine.Unit{ID: projected.ID, TypeID: definition.ID, OwnerID: "own", ArmyID: projected.ArmyID, TileID: "home", Domain: definition.Domain, Movement: definition.Movement, MaxMovement: definition.Movement, Health: 10, MaxHealth: 10, Firepower: 1, CargoCapacity: definition.TransportCapacity, CargoClasses: append([]string(nil), definition.CargoClasses...), Size: definition.Size, MaxFuel: definition.MaxFuel, Fuel: definition.MaxFuel, VisibilityRange: 1})
	}
	state.Units = append(state.Units, engine.Unit{ID: "enemy", TypeID: "plane", OwnerID: "enemy", TileID: "other", Domain: engine.DomainAir, Movement: 800, MaxMovement: 800, Health: 10, MaxHealth: 10})
	return state
}
func TestOwnedTransportActuallyLoadsReservedMediumThenSmallWithAtomicRestartAndCleanup(t *testing.T) {
	state := ownedCarrierTaskState(t)
	hash := state.Rules.ContentHash
	fixture := ownedTransportFixture()
	var err error
	input := func() ControllerInput {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		in := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: hash, CatalogHash: fixture.CatalogHash, EventSequence: state.EventSequence, Projection: p}
		for index := range state.AIControl.Players {
			if state.AIControl.Players[index].PlayerID == "own" {
				in.Work = &state.AIControl.Players[index]
			}
		}
		return in
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("transport"), RNG: noSettlementCheckpointRNG{}}
	var plan *OwnedTransportReservation
	for index, want := range []string{engine.CommandArmyLeave, engine.CommandEmbark, engine.CommandArmyLeave, engine.CommandEmbark} {
		in := input()
		if index == 0 {
			decision, err := ReserveOwnedTransport(context.Background(), in, "transport-1", "army:flight", "army:deck")
			if err != nil || decision.Reservation == nil {
				t.Fatal("real source reservation failed")
			}
			plan = decision.Reservation
		} else {
			plan, err = OwnedTransportFromWork(context.Background(), in)
			if err != nil || plan == nil {
				t.Fatal("ordinary restart lost immutable transport reservation")
			}
		}
		step, err := NextOwnedTransportCommand(context.Background(), in, *plan)
		if err != nil || step.Command == nil || step.Command.Type != want {
			t.Fatalf("source loading step%d=%+v %v", index, step, err)
		}
		transition, err := PrepareOwnedTransportCheckpoint(context.Background(), in, plan)
		if err != nil {
			t.Fatal(err)
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("transport-%d", index), ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: transition}
		if index == 0 {
			rejected := command
			rejected.Payload = []byte(`{"army_id":"foreign","unit_id":"medium"}`)
			if _, _, _, err := engine.Apply(state, rejected, state.Rules, sources); err == nil || len(state.AIControl.Players) != 0 {
				t.Fatal("rejected ordinary leave committed transport checkpoint")
			}
		}
		next, _, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
			t.Fatal("transport command work CAS replayed twice")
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
	in := input()
	plan, err = OwnedTransportFromWork(context.Background(), in)
	if err != nil || plan == nil {
		t.Fatal("completed source plan unavailable before cleanup")
	}
	step, err := NextOwnedTransportCommand(context.Background(), in, *plan)
	if err != nil || step.Status != retail.TaskComplete || step.Command != nil {
		t.Fatal("ordinary actual cargo membership not complete after four accepted commands")
	}
	for _, unit := range state.Units {
		if unit.ID == "medium" && unit.TransportID != "flex" || unit.ID == "small" && unit.TransportID != "small-deck" {
			t.Fatal("native forward reservation was reversed/repacked during execution")
		}
	}
	transition, err := PrepareOwnedTransportCheckpoint(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "transport-complete-pass", ActorPlayerID: "own", Type: engine.CommandRoundComplete, Payload: []byte(`{}`), AI: transition}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	state = next
	if restored, err := OwnedTransportFromWork(context.Background(), input()); err != nil || restored != nil {
		t.Fatal("ordinary source pass failed to clear completed reservation refs")
	}
}
