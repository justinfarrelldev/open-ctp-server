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

// Native temporary iteration does not discard a surviving partial source. After
// A fills to12, B gets its historical turn and takes A's reverse fitting prefix.
// AI-046 preserves the two excess units; it cannot manufacture rally completion.
func TestOwnedRallyCapacityPassPreservesBothLogicalSlotsEveryCommandRestart(t *testing.T) {
	for _, start := range []struct{ a, b, commands int }{{11, 3, 22}, {12, 2, 20}} {
		t.Run(fmt.Sprintf("%d-plus-%d", start.a, start.b), func(t *testing.T) {
			ctx := context.Background()
			state := ownedCapacityRallyState(t, start.a, start.b)
			in := ownedRallyPassInput(t, state)
			pass, err := BeginOwnedRallyPass(ctx, in, "capacity-pass", []string{"army:a", "army:b"}, "home", retail.GoalStrengthObservation{Known: true})
			if err != nil {
				t.Fatal(err)
			}
			sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("capacity-pass"), RNG: noSettlementCheckpointRNG{}}
			commands := 0
			for iteration := 0; iteration < 26; iteration++ {
				in = ownedRallyPassInput(t, state)
				if commands > 0 {
					pass, err = OwnedRallyPassFromWork(ctx, in)
					if err != nil {
						t.Fatal(err)
					}
				}
				step, err := NextOwnedRallyPassCommand(ctx, in, *pass, nil)
				if err != nil || !step.Known {
					t.Fatalf("capacity source task %+v/%v", step, err)
				}
				if step.Command == nil {
					if step.Status != retail.TaskInProgress || step.ReadyForGoal || step.Next == nil || !step.Next.Protocol.Done || step.Next.Protocol.Failed {
						t.Fatalf("surviving remainder fabricated failure/completion %+v", step)
					}
					pass = step.Next
					break
				}
				batch, err := NewControllerWorkBatch(ctx, in)
				if err != nil {
					t.Fatal(err)
				}
				work, err := PrepareOwnedRallyPassCheckpoint(ctx, batch.Input(), step.Next)
				if err != nil {
					t.Fatal(err)
				}
				if err := batch.Append(ctx, work); err != nil {
					t.Fatal(err)
				}
				work, err = batch.Checkpoint(ctx)
				if err != nil {
					t.Fatal(err)
				}
				command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("capacity-pass-%d-%d", start.a, commands), ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
				bad := command
				bad.Payload = []byte(`{}`)
				if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
					t.Fatal("failed ordinary insertion advanced partial merge history")
				}
				next, _, _, err := engine.Apply(state, command, state.Rules, sources)
				if err != nil {
					t.Fatal(err)
				}
				if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
					t.Fatal("stale partial merge work advanced twice")
				}
				raw, err := engine.CanonicalStateJSON(next)
				if err != nil {
					t.Fatal(err)
				}
				state, err = engine.DecodeCanonicalStateJSON(raw)
				if err != nil {
					t.Fatal(err)
				}
				commands++
			}
			if commands != start.commands || pass == nil || len(pass.Merges) != 2 || pass.Slots[0].Absorbed || pass.Slots[1].Absorbed || len(pass.Slots[0].UnitIDs) != 2 || len(pass.Slots[1].UnitIDs) != 12 {
				t.Fatalf("native history/capacity prefix count changed commands=%d pass=%+v", commands, pass)
			}
			counts := map[string]int{}
			seen := map[string]bool{}
			for _, u := range state.Units {
				if u.OwnerID != "own" {
					continue
				}
				if seen[u.ID] || u.ArmyID == "" {
					t.Fatal("orphaned or duplicated original unit")
				}
				seen[u.ID] = true
				counts[u.ArmyID]++
			}
			if len(seen) != 14 || counts["a"] != 2 || counts["b"] != 12 {
				t.Fatalf("actual excess-source conservation changed %+v", counts)
			}
			// Persist the exhausted IN_PROGRESS source pass on an actual ordinary pass.
			in = ownedRallyPassInput(t, state)
			work, err := PrepareOwnedRallyPassCheckpoint(ctx, in, pass)
			if err != nil {
				t.Fatal(err)
			}
			state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "capacity-source-terminal", ActorPlayerID: "own", Type: engine.CommandPass, AI: work}, state.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := OwnedRallyPassFromWork(ctx, ownedRallyPassInput(t, state))
			if err != nil || restored == nil || !restored.Protocol.Done || restored.Protocol.ReadyForGoal {
				t.Fatal("ordinary pass lost retained partial source truth", err)
			}
		})
	}
}
