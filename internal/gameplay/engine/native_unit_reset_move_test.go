package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

// ArmyData::MoveToNextPoint schedules Detrench for entrenched OR entrenching
// members. An actual ordinary move must not preserve pending defense for reset.
func TestNativeUnitResetOrdinaryMoveCancelsEntrenching(t *testing.T) {
	state, _ := nativeExactMovementState(t, func(_ *State, rt *rules.RuntimeRules) { rt.NativeUnitResetVersion = rules.NativeUnitResetVersion })
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	payload, _ := json.Marshal(unitPayload{UnitID: "unit"})
	fortify := Command{SchemaVersion: CommandSchemaV1, ID: "fortify", ActorPlayerID: "player-a", Type: CommandFortify, Payload: payload}
	fortified, _, _, err := ApplyContext(context.Background(), state, fortify, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if fortified.Units[0].Fortified || !fortified.Units[0].NativeMovement.ResetFlags.Entrenching {
		t.Fatal("source fortify not pending")
	}
	payload, _ = json.Marshal(moveUnitPayload{UnitID: "unit", Path: []string{state.Tiles[1].ID}})
	move := Command{SchemaVersion: CommandSchemaV1, ID: "move", ActorPlayerID: "player-a", Type: CommandMoveUnit, Payload: payload}
	moved, _, _, err := ApplyContext(context.Background(), fortified, move, fortified.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if moved.Units[0].Fortified || moved.Units[0].NativeMovement.ResetFlags.Entrenching {
		t.Fatal("ordinary movement retained pending entrenchment")
	}
	if !fortified.Units[0].NativeMovement.ResetFlags.Entrenching {
		t.Fatal("move trial mutated original flags")
	}
}
