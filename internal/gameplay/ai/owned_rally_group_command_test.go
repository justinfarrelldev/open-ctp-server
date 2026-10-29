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

func TestOwnedRallyGroupActualReverseTransfersAndVirtualCreationRestartAtomically(t *testing.T) {
	for _, virtual := range []bool{false, true} {
		t.Run(fmt.Sprintf("virtual-target-%t", virtual), func(t *testing.T) {
			state := ownedCarrierTaskState(t)
			target, source := "army:deck", "army:flight"
			wantTransfers := []string{"small", "medium"}
			steps := 4
			if virtual {
				target = "unit:medium"
				source = "army:deck"
				wantTransfers = []string{"small-deck", "flex"}
				steps = 5
				for index := range state.Units {
					if state.Units[index].ID == "medium" {
						state.Units[index].ArmyID = ""
					}
				}
				for index := range state.Armies {
					if state.Armies[index].ID == "flight" {
						state.Armies[index].UnitIDs = []string{"small"}
					}
				}
			}
			initial := make(map[string][2]int)
			for _, unit := range state.Units {
				initial[unit.ID] = [2]int{unit.Movement, unit.Fuel}
			}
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
			sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("rally"), RNG: noSettlementCheckpointRNG{}}
			begin, err := BeginOwnedRallyGroup(context.Background(), input(), "rally-group-1", target, source)
			if err != nil || begin.Group == nil {
				t.Fatalf("actual ordinary native group begin=%+v %v", begin, err)
			}
			group := begin.Group
			for index, id := range wantTransfers {
				if group.Transfers[index] != id {
					t.Fatal("native reversed source transfer order changed")
				}
			}
			for index := 0; index < steps; index++ {
				in := input()
				if index > 0 {
					group, err = OwnedRallyGroupFromWork(context.Background(), in)
					if err != nil || group == nil {
						t.Fatal("ordinary restart lost rally source grouping plan")
					}
				}
				step, err := NextOwnedRallyGroupCommand(context.Background(), in, *group)
				if err != nil || !step.Known || step.Status != retail.TaskInProgress || step.Command == nil {
					t.Fatalf("actual rally step%d=%+v %v", index, step, err)
				}
				offset := 0
				if virtual {
					offset = 1
				}
				if index < offset {
					if step.Command.Type != engine.CommandArmyCreate {
						t.Fatal("virtual target was not created by the ordinary command")
					}
				} else {
					transfer := (index - offset) / 2
					kind := engine.CommandArmyLeave
					if (index-offset)%2 == 1 {
						kind = engine.CommandArmyJoin
					}
					if step.Command.Type != kind || step.Command.EntityID != wantTransfers[transfer] {
						t.Fatal("source reverse leave/join command order changed")
					}
				}
				transition, err := PrepareOwnedRallyGroupCheckpoint(context.Background(), in, group)
				if err != nil {
					t.Fatal(err)
				}
				command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("rally-step-%d", index), ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: transition}
				if index == 0 {
					bad := command
					if virtual {
						bad.Payload = []byte(`{"army_id":"bad","unit_ids":["enemy"]}`)
					} else {
						bad.Payload = []byte(`{"army_id":"foreign","unit_id":"small"}`)
					}
					if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil || len(state.AIControl.Players) != 0 {
						t.Fatal("rejected ordinary group operation committed private progress")
					}
				}
				next, _, _, err := engine.Apply(state, command, state.Rules, sources)
				if err != nil {
					t.Fatal(err)
				}
				if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
					t.Fatal("stale rally task work applied twice")
				}
				canonical, err := engine.CanonicalStateJSON(next)
				if err != nil {
					t.Fatal(err)
				}
				state, err = engine.DecodeCanonicalStateJSON(canonical)
				if err != nil {
					t.Fatal(err)
				}
				for _, unit := range state.Units {
					if [2]int{unit.Movement, unit.Fuel} != initial[unit.ID] {
						t.Fatal("ordinary grouping granted/spent movement or fuel outside shared authority")
					}
				}
			}
			in := input()
			group, err = OwnedRallyGroupFromWork(context.Background(), in)
			if err != nil || group == nil {
				t.Fatal(err)
			}
			complete, err := NextOwnedRallyGroupCommand(context.Background(), in, *group)
			if err != nil || !complete.Known || complete.Status != retail.TaskComplete || complete.Command != nil {
				t.Fatal("grouping completed without all actual accepted target memberships")
			}
			for _, unit := range state.Units {
				for _, id := range append(append([]string(nil), group.TargetUnits...), group.Transfers...) {
					if unit.ID == id && unit.ArmyID != group.TargetArmyID {
						t.Fatal("actual target membership contradicted task completion")
					}
				}
			}
			cleanup, err := PrepareOwnedRallyGroupCheckpoint(context.Background(), in, nil)
			if err != nil {
				t.Fatal(err)
			}
			state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "rally-terminal-pass", ActorPlayerID: "own", Type: engine.CommandRoundComplete, Payload: []byte(`{}`), AI: cleanup}, state.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			if restored, err := OwnedRallyGroupFromWork(context.Background(), input()); err != nil || restored != nil {
				t.Fatal("actual terminal source pass retained rally grouping refs")
			}
		})
	}
}
