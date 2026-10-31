package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

func TestNativeSourceProbeDenySurvivesExecutionCloneAndCannotBecomeStoredAuthority(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	sources := fixtureSources()
	sources.context = context.Background()
	command := Command{SchemaVersion: CommandSchemaV1, ID: "parent", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
	actual, _, _, err := planningCommandTrial(state, command, mustNativeBirthRuntime(t, state), sources)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := CurrentNativeSourceExecutionFrame(actual)
	if err != nil {
		t.Fatal(err)
	}
	sources.nativePreflight = true
	probeCommand := command
	probeCommand.ID = "probe"
	probeCommand.Payload = []byte(`{"unit_id":"mover","path":["t2"]}`)
	probe, _, _, err := planningCommandTrial(actual, probeCommand, mustNativeBirthRuntime(t, actual), sources)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := canonicalClone(probe)
	if err != nil {
		t.Fatal(err)
	}
	if !clone.NativeSourcePreflight {
		t.Fatal("internal execution clone erased source probe denial")
	}
	if _, err := CurrentNativeSourceExecutionFrame(clone); err == nil {
		t.Fatal("cloned probe became current physical authority")
	}
	if err := ValidateNativeSourceExecutionFrame(clone, frame, NativeSourceStagePhysicalResolution, "zzz"); err == nil {
		t.Fatal("borrowed real frame bypassed cloned probe denial")
	}
	if _, err := CanonicalStateJSON(clone); err == nil {
		t.Fatal("source probe could become stored canonical evidence")
	}
	if _, err := GameplayStateJSON(clone); err == nil {
		t.Fatal("source probe could become gameplay hash evidence")
	}
	if _, err := GameplayArtifactHash(clone, nil); err == nil {
		t.Fatal("source probe could become artifact proof")
	}
	sleep := Command{SchemaVersion: CommandSchemaV1, ID: "normal-laundering", ActorPlayerID: "zzz", Type: CommandSleep, Payload: []byte(`{"unit_id":"mover"}`)}
	if _, _, _, err := ApplyContext(context.Background(), clone, sleep, clone.Rules, fixtureSources()); err == nil {
		t.Fatal("normal ApplyContext cleared an already-denied input")
	}
	if _, _, _, err := ApplyContext(context.Background(), actual, sleep, actual.Rules, fixtureSources()); err != nil {
		t.Fatal("genuine source authority could not submit normal command", err)
	}
}
