package engine

import "testing"

func TestEndActorRemoveDeadPlayersBindsOnce(t *testing.T) {
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript)
	s, _ := nativeSourceYearCallback(t, &state, r, 1)
	e := state.NativeSourceTurn.Events.Current
	e.Callback = NativeSourceCallbackRemoveDeadPlayers
	e.CallbackOrdinal = 1
	once := func() nativeSourceCallbackScope {
		scope, err := openNativeSourceCallbackScope(&state, s.actor, e.Callback)
		if err != nil {
			t.Fatal(err)
		}
		return scope
	}
	bind := testing.AllocsPerRun(3, func() { once() })
	work := testing.AllocsPerRun(3, func() {
		scope := once()
		next, err := s.removeNativeSourceDeadPlayers(scope, "normal")
		if err != nil || next != "normal" {
			t.Fatal(next, err)
		}
	})
	if work > bind*1.3 {
		t.Fatalf("RemoveDeadPlayers repeated admission: %.0f allocations vs %.0f to bind", work, bind)
	}
}
