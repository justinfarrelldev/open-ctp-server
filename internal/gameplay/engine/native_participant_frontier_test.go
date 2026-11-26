package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestValidatedParticipantFrontierReadsWithoutCloningCursor(t *testing.T) {
	s := nativeParticipantLifecycleFixture(t)
	const actor = "robot"
	s, e := ConstructNativeParticipant(context.Background(), s, NativeParticipantSetup{PlayerID: actor, NationID: "nation-robot", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerAI, Gender: rules.NativeGenderFemale})
	if e != nil {
		t.Fatal(e)
	}
	r, e := runtimeRulesForState(s)
	if e != nil {
		t.Fatal(e)
	}
	read := func() {
		v, ok, e := nativeParticipantFrontierFor(s, actor, r)
		if !ok || e != nil || v.invocation != 1 || v.genesisTurn != 1 || v.identity == "" {
			t.Fatal(v, ok, e)
		}
	}
	owned := testing.AllocsPerRun(5, func() {
		_, e := nativeParticipantCursorFor(s, actor, r)
		if e != nil {
			t.Fatal(e)
		}
	})
	if n := testing.AllocsPerRun(5, read); n >= owned {
		t.Fatalf("read cloned cursor: %.0f vs %.0f", n, owned)
	}
	nationForID(&s, "nation-robot").NativeParticipant.NativeIdentityHash = "rebound"
	if _, ok, e := nativeParticipantFrontierFor(s, actor, r); e == nil || ok {
		t.Fatal("trusted mutated cursor")
	}
}
