package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

func TestNativeSourceInitialActorDoesNotRetroactivelyIncludeLateNeutralZero(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	state.Revision, state.EventSequence = 1, 1
	state.Barbarians = &BarbarianState{PlayerID: "actual-late-zero"}
	if err := ensureBarbarianActor(&state, mustNativeBirthRuntime(t, state)); err != nil {
		t.Fatal(err)
	}
	frame, err := CurrentNativeSourceExecutionFrame(state)
	if err != nil || frame.Actor() != "zzz" || frame.Stage() != NativeSourceStagePlayerBegin {
		t.Fatal("late source0 birth rewrote genuine initial source participant cohort", frame, err)
	}
}
