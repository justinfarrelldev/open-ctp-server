package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

func TestNativeSourcePreflightDoesNotMintPhysicalPermissionFrame(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSimultaneous)
	state.Phase.ResolutionLocked = true
	command := Command{SchemaVersion: CommandSchemaV1, ID: "not-executed", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
	sources := fixtureSources()
	sources.context = context.Background()
	sources.nativePreflight = true
	trial, _, _, err := planningCommandTrial(state, command, mustNativeBirthRuntime(t, state), sources)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := CurrentNativeSourceExecutionFrame(trial)
	if !errors.Is(err, ErrNativeSourceFrameUnavailable) || trial.NativeSourceTurn.Generation != 1 || trial.NativeSourceTurn.Stage != NativeSourceStagePlayerBegin {
		t.Fatal("mechanical preflight exposed/minted source execution", frame, err)
	}
	if err := ValidateNativeSourceExecutionFrame(trial, frame, NativeSourceStagePhysicalResolution, "zzz"); err == nil {
		t.Fatal("preflight could launch/consume cached nuclear intent")
	}
}
func TestNativeSourceSequentialActorBeginCannotFallThroughLegacyAdvance(t *testing.T) {
	for _, mode := range []string{turns.ModeSequential, turns.ModeLongTurn} {
		state := nativeSourceTurnFixture(t, mode)
		_, _, _, err := ApplyContext(context.Background(), state, Command{SchemaVersion: CommandSchemaV1, ID: "next-actor", ActorPlayerID: "zzz", Type: CommandPass}, state.Rules, fixtureSources())
		if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || state.Phase.ActivePlayerIndex != 0 || state.Phase.Turn != 1 {
			t.Fatal("native actor advanced without actual Begin callbacks", mode, err)
		}
	}
}
