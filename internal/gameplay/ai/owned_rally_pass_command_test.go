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

func ownedRallyPassInput(t *testing.T, state engine.State) ControllerInput {
	t.Helper()
	p, err := visibility.Project(state, "own")
	if err != nil {
		t.Fatal(err)
	}
	in := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Projection: p, EventSequence: state.EventSequence}
	for i := range state.AIControl.Players {
		if state.AIControl.Players[i].PlayerID == "own" {
			in.Work = &state.AIControl.Players[i]
		}
	}
	return in
}

// Source RallyTroops: A moves to B then Group_With reverses B; AI-041 excludes
// stale reciprocal undo. Native logical agents remain A/B across physical create,
// leave, join and source army deletion. Every body command uses production work.
func TestOwnedRallyPassProductionMoveOrVirtualGroupingAndEveryCommandRestart(t *testing.T) {
	for _, virtual := range []bool{false, true} {
		t.Run(fmt.Sprintf("virtual-%t", virtual), func(t *testing.T) {
			ctx := context.Background()
			state := ownedCarrierTaskState(t)
			ids := []string{"army:deck", "army:flight"}
			target := "home"
			wantCommands := 5
			if virtual {
				ids = []string{"unit:medium", "army:deck"}
				for i := range state.Units {
					if state.Units[i].ID == "medium" {
						state.Units[i].ArmyID = ""
					}
				}
				state.Armies[0].UnitIDs = []string{"small"}
			} else {
				target = "rendezvous"
				state.Tiles = append(state.Tiles, engine.Tile{ID: "middle", X: 1, Terrain: engine.TerrainPlains, Open: true}, engine.Tile{ID: target, X: 2, Terrain: engine.TerrainPlains, Open: true})
				for i := range state.Units {
					if state.Units[i].ArmyID == "flight" {
						state.Units[i].TileID = target
					}
				}
			}
			in := ownedRallyPassInput(t, state)
			pass, err := BeginOwnedRallyPass(ctx, in, "goal-rally", ids, target, retail.GoalStrengthObservation{Known: true})
			if err != nil {
				t.Fatal(err)
			}
			sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("production-rally"), RNG: noSettlementCheckpointRNG{}}
			commands := 0
			lastAction := ""
			for iteration := 0; iteration < 16; iteration++ {
				in = ownedRallyPassInput(t, state)
				if iteration > 0 {
					pass, err = OwnedRallyPassFromWork(ctx, in)
					if err != nil || pass == nil {
						t.Fatal("production pass lost on canonical restart", err)
					}
				}
				step, err := NextOwnedRallyPassCommand(ctx, in, *pass, nil)
				if err != nil || !step.Known {
					t.Fatalf("production source body %+v/%v", step, err)
				}
				if step.Next == nil {
					t.Fatal("source pass omitted next work")
				}
				if step.Command == nil {
					if !step.ReadyForGoal || step.Status != retail.TaskComplete {
						t.Fatalf("physical bodies did not reach source rally completion %+v", step)
					}
					pass = step.Next
					break
				}
				if step.Next.Protocol.Pending != nil {
					if step.Next.Protocol.Pending.Kind == retail.RallyMoveCounter {
						t.Fatal("AI-041 stale reciprocal undid actual co-location")
					}
					lastAction = step.Next.Protocol.Pending.ID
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
				command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("production-rally-%t-%d", virtual, commands), ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
				bad := command
				bad.Payload = []byte(`{}`)
				if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
					t.Fatal("failed ordinary command committed pass/alias progress")
				}
				next, _, _, err := engine.Apply(state, command, state.Rules, sources)
				if err != nil {
					t.Fatal(err)
				}
				if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
					t.Fatal("stale production rally work advanced twice")
				}
				saved, err := engine.CanonicalStateJSON(next)
				if err != nil {
					t.Fatal(err)
				}
				state, err = engine.DecodeCanonicalStateJSON(saved)
				if err != nil {
					t.Fatal(err)
				}
				commands++
			}
			if commands != wantCommands || lastAction == "" || pass == nil || !pass.Protocol.Done || !pass.Protocol.ReadyForGoal {
				t.Fatalf("production command/body count or ready truth incorrect commands=%d pass=%+v", commands, pass)
			}
			if pass.ExecutionVersion != OwnedRallyExecutionVersion || !pass.Slots[1].Disabled || !virtual && !pass.Slots[0].Disabled || virtual && pass.Slots[0].Disabled {
				t.Fatal("actual move/group callbacks lost source flags or disabled unchanged target")
			}
			if !pass.Slots[1].Absorbed || pass.Slots[0].AgentID == "unit:medium" {
				t.Fatal("actual grouping did not durably advance logical aliases")
			}
			in = ownedRallyPassInput(t, state)
			work, err := PrepareOwnedRallyPassCheckpoint(ctx, in, pass)
			if err != nil {
				t.Fatal(err)
			}
			next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("rally-terminal-%t", virtual), ActorPlayerID: "own", Type: engine.CommandPass, AI: work}, state.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			state = next
			in = ownedRallyPassInput(t, state)
			restored, err := OwnedRallyPassFromWork(ctx, in)
			if err != nil || restored == nil || !restored.Protocol.ReadyForGoal {
				t.Fatal("ordinary terminal pass lost source completion")
			}
			clear, err := PrepareOwnedRallyPassCheckpoint(ctx, in, nil)
			if err != nil {
				t.Fatal(err)
			}
			draft := in
			draft.Work = &clear.Next
			cleared, err := OwnedRallyPassFromWork(ctx, draft)
			if err != nil || cleared != nil {
				t.Fatal("terminal production pass did not clear")
			}
			// A tombstone retains the source generation: reusing a parent goal name
			// cannot resurrect any old body action IDs or immutable births.
			liveID := restored.Slots[0].AgentID
			reborn, err := BeginOwnedRallyPass(ctx, draft, "goal-rally", []string{liveID}, target, retail.GoalStrengthObservation{Known: true})
			if err != nil || reborn.Generation != restored.Generation+1 || reborn.Protocol.TaskID == restored.Protocol.TaskID {
				t.Fatal("cleared source pass resurrected old protocol generation", err)
			}
		})
	}
}
