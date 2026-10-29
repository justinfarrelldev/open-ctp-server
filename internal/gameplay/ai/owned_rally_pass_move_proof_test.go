package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestOwnedRallyPassCanonicalMoveEndpointWithoutBoundMembershipDoesNotSucceed(t *testing.T) {
	ctx := context.Background()
	state := ownedCarrierTaskState(t)
	state.Tiles = append(state.Tiles, engine.Tile{ID: "middle", X: 1, Terrain: engine.TerrainPlains, Open: true}, engine.Tile{ID: "rendezvous", X: 2, Terrain: engine.TerrainPlains, Open: true})
	for i := range state.Units {
		if state.Units[i].ArmyID == "flight" {
			state.Units[i].TileID = "rendezvous"
		}
	}
	in := ownedRallyPassInput(t, state)
	pass, err := BeginOwnedRallyPass(ctx, in, "goal-rally", []string{"army:deck", "army:flight"}, "rendezvous", retail.GoalStrengthObservation{Known: true})
	if err != nil {
		t.Fatal(err)
	}
	step, err := NextOwnedRallyPassCommand(ctx, in, *pass, nil)
	if err != nil || step.Command == nil || step.Next.Move == nil {
		t.Fatal("rally route did not begin", err)
	}
	work, err := PrepareOwnedRallyPassCheckpoint(ctx, in, step.Next)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("rally-proof"), RNG: noSettlementCheckpointRNG{}}
	state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "rally-proof-move", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	// Genuine ordinary intervening disbanding leaves both units at the endpoint,
	// but no longer in the immutable logical mover's physical army.
	for i, id := range []string{"flex", "small-deck"} {
		payload, _ := json.Marshal(map[string]string{"unit_id": id, "army_id": "deck"})
		state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("rally-proof-leave-%d", i), ActorPlayerID: "own", Type: engine.CommandArmyLeave, Payload: payload}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
	}
	in = ownedRallyPassInput(t, state)
	pass, err = OwnedRallyPassFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	step, err = NextOwnedRallyPassCommand(ctx, in, *pass, nil)
	if err != nil || step.Status != retail.TaskFailed || step.ReadyForGoal || step.Command != nil {
		t.Fatalf("positions laundered lost physical actor membership into source success: %+v/%v", step, err)
	}
}
