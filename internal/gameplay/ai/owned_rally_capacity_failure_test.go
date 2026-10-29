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

func TestOwnedRallyPartialFailureAfterAcceptedInsertionRemainsTerminalAndClearable(t *testing.T) {
	ctx := context.Background()
	state := ownedCapacityRallyState(t, 10, 4)
	in := ownedRallyPassInput(t, state)
	pass, err := BeginOwnedRallyPass(ctx, in, "partial-failure", []string{"army:a", "army:b"}, "home", retail.GoalStrengthObservation{Known: true})
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("partial-failure"), RNG: noSettlementCheckpointRNG{}}
	for i := 0; i < 2; i++ {
		in = ownedRallyPassInput(t, state)
		if i > 0 {
			pass, err = OwnedRallyPassFromWork(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
		}
		step, err := NextOwnedRallyPassCommand(ctx, in, *pass, nil)
		if err != nil || step.Command == nil {
			t.Fatal("first selected unit failed ordinary transfer", err)
		}
		work, err := PrepareOwnedRallyPassCheckpoint(ctx, in, step.Next)
		if err != nil {
			t.Fatal(err)
		}
		state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("partial-failure-%d", i), ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
	}
	// A real intervening ordinary departure invalidates the protected remainder
	// AFTER one selected unit already joined A. Accepted physical changes remain;
	// the failed AI task must not revalidate the old alias as an unmodified army.
	payload, _ := json.Marshal(map[string]string{"unit_id": "b-00", "army_id": "b"})
	state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "partial-failure-external-leave", ActorPlayerID: "own", Type: engine.CommandArmyLeave, Payload: payload}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	in = ownedRallyPassInput(t, state)
	pass, err = OwnedRallyPassFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	step, err := NextOwnedRallyPassCommand(ctx, in, *pass, nil)
	if err != nil || !step.Known || step.Status != retail.TaskFailed || step.Next == nil || !step.Next.Protocol.Done || step.Command != nil {
		t.Fatalf("failed physical prefix cannot terminate/clear %+v/%v", step, err)
	}
	work, err := PrepareOwnedRallyPassCheckpoint(ctx, in, step.Next)
	if err != nil {
		t.Fatal(err)
	}
	draft := in
	draft.Work = &work.Next
	again, err := NextOwnedRallyPassCommand(ctx, draft, *step.Next, nil)
	if err != nil || again.Status != retail.TaskFailed {
		t.Fatal("terminal failed pass revalidated changed physical cohort", err)
	}
	if _, err := PrepareOwnedRallyPassCheckpoint(ctx, draft, nil); err != nil {
		t.Fatal("terminal failed pass cannot release original reservations", err)
	}
}
