package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeUnitMovementOrdinaryMoveRetainsFractionAndRejectsNextStep(t *testing.T) {
	state, _ := nativeExactMovementState(t, func(_ *State, rt *rules.RuntimeRules) {
		for n := range rt.Movement.Terrains {
			rt.Movement.Terrains[n].Cost = 2
		}
	})
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	if err := SetNativeUnitMovement(&state.Units[0], 2.25); err != nil {
		t.Fatal(err)
	}
	first := false
	state.Units[0].FirstMove = &first
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(moveUnitPayload{UnitID: "unit", Path: []string{state.Tiles[1].ID}})
	command := Command{SchemaVersion: CommandSchemaV1, ID: "exact-move", ActorPlayerID: "player-a", Type: CommandMoveUnit, Payload: payload}
	next, _, _, err := ApplyContext(context.Background(), state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal("normal body did not consume exact MP", err)
	}
	unit, known := unitByID(next, "unit")
	if !known || unit.NativeMovement.Current != .25 || unit.Movement != 0 {
		t.Fatal("normal movement spent the integer mirror", unit)
	}
	after, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	next, err = DecodeCanonicalStateJSON(after)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ = json.Marshal(moveUnitPayload{UnitID: "unit", Path: []string{state.Tiles[0].ID}})
	command.ID = "too-little"
	command.Payload = payload
	if _, _, _, err := ApplyContext(context.Background(), next, command, next.Rules, fixtureSources()); err == nil {
		t.Fatal("fractional remainder granted an entire next step")
	}
	unchanged, err := CanonicalStateJSON(state)
	if err != nil || string(unchanged) != string(raw) {
		t.Fatal("normal trial mutated input", err)
	}
}
