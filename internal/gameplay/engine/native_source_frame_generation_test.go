package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

// Source frame generation identifies the actual callback scope only. Reading
// the reference cannot advance source chronology or authorize another stage.
func TestNativeSourceFrameGenerationReadOnlyRestartAndProbeDenial(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	frame, err := CurrentNativeSourceExecutionFrame(state)
	if err != nil || frame.Generation() != 1 {
		t.Fatal(frame, err)
	}
	for i := 0; i < 3; i++ {
		current, err := CurrentNativeSourceExecutionFrame(state)
		if err != nil || current.Generation() != frame.Generation() || state.NativeSourceTurn.Generation != 1 {
			t.Fatal("read advanced source callback", current, err)
		}
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	current, err := CurrentNativeSourceExecutionFrame(restored)
	if err != nil || current.Generation() != frame.Generation() {
		t.Fatal("restart changed reference", current, err)
	}
	if err := ValidateNativeSourceExecutionFrame(restored, frame, NativeSourceStagePlayerBegin, "aaa"); err == nil {
		t.Fatal("generation reference granted foreign authority")
	}
	sources := fixtureSources()
	sources.context = context.Background()
	sources.nativePreflight = true
	command := Command{SchemaVersion: CommandSchemaV1, ID: "probe-generation", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
	probe, _, _, err := planningCommandTrial(state, command, mustNativeBirthRuntime(t, state), sources)
	if err != nil {
		t.Fatal(err)
	}
	unavailable, err := CurrentNativeSourceExecutionFrame(probe)
	if err == nil || unavailable.Generation() != 0 {
		t.Fatal("probe exposed usable generation", unavailable, err)
	}
	if err := ValidateNativeSourceExecutionFrame(probe, frame, NativeSourceStagePlayerBegin, "zzz"); err == nil {
		t.Fatal("copied generation bypassed denial")
	}
	if (NativeSourceExecutionFrame{}).Generation() != 0 {
		t.Fatal("zero frame invented a callback")
	}
}
