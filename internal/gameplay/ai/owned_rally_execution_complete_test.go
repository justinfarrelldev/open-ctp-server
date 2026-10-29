package ai

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestOwnedRallyExecutionCompletionAfterActualPrefixRetainsAttemptBinding(t *testing.T) {
	ctx := context.Background()
	state := ownedCapacityRallyState(t, 2, 2)
	state.Tiles = append(state.Tiles, engine.Tile{ID: "middle", X: 1, Terrain: engine.TerrainPlains, Open: true}, engine.Tile{ID: "rendezvous", X: 2, Terrain: engine.TerrainPlains, Open: true})
	for i := range state.Units {
		if state.Units[i].ArmyID == "a" {
			state.Units[i].Movement = 100
		}
		if state.Units[i].ArmyID == "b" {
			state.Units[i].TileID = "rendezvous"
		}
	}
	// Ten noncommitted own occupants fill the intermediate cell only AFTER
	// A's actual affordable prefix. B's destination remains enterable; one full
	// neighboring cell and at most one partial satisfy native RallyComplete.
	prototype := state.Units[1]
	for i := 0; i < 10; i++ {
		u := prototype
		u.ID = fmt.Sprintf("stationary-%02d", i)
		u.ArmyID = ""
		u.TileID = "middle"
		state.Units = append(state.Units, u)
	}
	in := ownedRallyPassInput(t, state)
	pass, err := BeginOwnedRallyPass(ctx, in, "prefix-completes", []string{"army:a", "army:b"}, "rendezvous", retail.GoalStrengthObservation{Known: true})
	if err != nil {
		t.Fatal(err)
	}
	step, err := NextOwnedRallyPassCommand(ctx, in, *pass, nil)
	if err != nil || step.Command == nil || step.Next.Move == nil {
		t.Fatalf("full neighboring force prefix missing step=%+v protocol=%+v err=%v", step, step.Next.Protocol, err)
	}
	work, err := PrepareOwnedRallyPassCheckpoint(ctx, in, step.Next)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("prefix-completes"), RNG: noSettlementCheckpointRNG{}}
	state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "prefix-completes", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	in = ownedRallyPassInput(t, state)
	pass, err = OwnedRallyPassFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	step, err = NextOwnedRallyPassCommand(ctx, in, *pass, nil)
	if err != nil || !step.ReadyForGoal || step.Command != nil || step.Next.Protocol.Pair != nil {
		t.Fatal("AI-041 completed full neighbors not short-circuited", err)
	}
	if _, err := PrepareOwnedRallyPassCheckpoint(ctx, in, step.Next); err != nil {
		t.Fatal("completed short-circuit erased last execution attempt source pair", err)
	}
}
