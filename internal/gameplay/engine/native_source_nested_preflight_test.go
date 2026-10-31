package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

func TestNativeSourceNestedProbeCannotBorrowCurrentRealParentFrame(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	source := fixtureSources()
	source.context = context.Background()
	command := Command{SchemaVersion: CommandSchemaV1, ID: "actual-parent", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
	actual, _, _, err := planningCommandTrial(state, command, mustNativeBirthRuntime(t, state), source)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := CurrentNativeSourceExecutionFrame(actual)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeSourceExecutionFrame(actual, frame, NativeSourceStagePhysicalResolution, "zzz"); err != nil {
		t.Fatal("actual parent frame was not current", err)
	}
	source.nativePreflight = true
	probeCommand := command
	probeCommand.ID = "nested-probe"
	probeCommand.Payload = []byte(`{"unit_id":"mover","path":["t2"]}`)
	probe, _, _, err := planningCommandTrial(actual, probeCommand, mustNativeBirthRuntime(t, actual), source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CurrentNativeSourceExecutionFrame(probe); err == nil {
		t.Fatal("nested preflight inherited actual parent's physical execution scope")
	}
	if err := ValidateNativeSourceExecutionFrame(probe, frame, NativeSourceStagePhysicalResolution, "zzz"); err == nil {
		t.Fatal("previously minted actual frame bypassed nested preflight denial")
	}
	if err := ValidateNativeSourceExecutionFrame(actual, frame, NativeSourceStagePhysicalResolution, "zzz"); err != nil || actual.Units[0].TileID != "t1" {
		t.Fatal("probe modified actual parent frame/body", err)
	}
}
