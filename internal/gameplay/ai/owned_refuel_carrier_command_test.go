package ai

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedRefuelCarrierMissionActuallyLoadsBothReservedAircraftAndRefillsOrdinarily(t *testing.T) {
	state := ownedCarrierTaskState(t)
	for index := range state.Units {
		if state.Units[index].MaxFuel > 0 {
			state.Units[index].Fuel = 400
		}
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("refuel-carrier"), RNG: noSettlementCheckpointRNG{}}
	input := func() ControllerInput {
		p, err := visibility.Project(state, "own")
		if err != nil {
			t.Fatal(err)
		}
		in := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Projection: p, EventSequence: state.EventSequence}
		for index := range state.AIControl.Players {
			if state.AIControl.Players[index].PlayerID == "own" {
				in.Work = &state.AIControl.Players[index]
			}
		}
		return in
	}
	begin, err := BeginOwnedRefuelMission(context.Background(), input(), "refuel-carrier-1", "army:flight")
	if err != nil || !begin.Known || begin.Mission == nil || begin.Mission.Transport == nil {
		t.Fatalf("real source carrier refuel begin=%+v %v", begin, err)
	}
	mission := begin.Mission
	for index, want := range []string{engine.CommandArmyLeave, engine.CommandEmbark, engine.CommandArmyLeave, engine.CommandEmbark} {
		in := input()
		if index > 0 {
			mission, err = OwnedRefuelFromWork(context.Background(), in)
			if err != nil || mission == nil {
				t.Fatal("carrier refuel mission lost across actual canonical restart")
			}
		}
		step, err := NextOwnedRefuelCommand(context.Background(), in, *mission)
		if err != nil || step.Command == nil || step.Command.Type != want || step.Status == retail.TaskComplete {
			t.Fatalf("actual reserved carrier refuel step%d=%+v %v", index, step, err)
		}
		transition, err := PrepareOwnedRefuelCheckpoint(context.Background(), in, mission)
		if err != nil {
			t.Fatal(err)
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("refuel-carrier-%d", index), ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: transition}
		next, _, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
			t.Fatal("refuel carrier task stale work CAS applied twice")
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
	mission, err = OwnedRefuelFromWork(context.Background(), in)
	if err != nil || mission == nil {
		t.Fatal(err)
	}
	step, err := NextOwnedRefuelCommand(context.Background(), in, *mission)
	if err != nil || !step.Known || step.Status != retail.TaskComplete || step.Command != nil {
		t.Fatal("actual reserved aircraft membership did not complete refuel mission")
	}
	transition, err := PrepareOwnedRefuelCheckpoint(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "refuel-carrier-terminal-pass", ActorPlayerID: "own", Type: engine.CommandRoundComplete, Payload: []byte(`{}`), AI: transition}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range state.Units {
		if unit.ID == "medium" && (unit.TransportID != "flex" || unit.Fuel != unit.MaxFuel) || unit.ID == "small" && (unit.TransportID != "small-deck" || unit.Fuel != unit.MaxFuel) {
			t.Fatal("ordinary reserved carrier membership/refill contradicted mission completion")
		}
	}
	if mission, err := OwnedRefuelFromWork(context.Background(), input()); err != nil || mission != nil {
		t.Fatal("ordinary pass retained completed carrier refuel task refs")
	}
}
