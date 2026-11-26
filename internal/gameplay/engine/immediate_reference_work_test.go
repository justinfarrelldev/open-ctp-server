package engine

import "testing"

func TestEmptyCallbackDoesNotResolveFreshReferenceTwice(t *testing.T) {
	s := unrankedMatchingFixture(t)
	e := s.state.NativeSourceTurn.Events.Current
	e.Kind, e.Callback, e.CallbackOrdinal = NativeSourceEventBeginEndGame, NativeSourceCallbackBeginEndGame, 0
	measure := func(body func(*nativeSourceResolutionSession) error) float64 {
		return testing.AllocsPerRun(4, func() {
			state := *s.state
			session := *s
			session.state = &state
			if err := body(&session); err != nil {
				t.Fatal(err)
			}
			if state.NativeSourceTurn.Events.Current != nil {
				t.Fatal("literal callback not consumed")
			}
		})
	}
	one := measure(func(s *nativeSourceResolutionSession) error {
		_, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackBeginEndGame)
		if err != nil {
			return err
		}
		return s.finishCurrentSourceEvent()
	})
	actual := measure(func(s *nativeSourceResolutionSession) error {
		return s.runLiteralBeginEndGameEvent(callbackNeedsAdmission, nil)
	})
	t.Logf("single admission %.0f, handler %.0f", one, actual)
	if actual > one+8 {
		t.Fatal("resolved the same world/actor/callback again")
	}
	w := s.state.NativeSourceTurn.Scheduler.Slots[2].Work
	w.TotalAgents = 42
	if err := s.runLiteralBeginEndGameEvent(callbackNeedsAdmission, nil); err == nil || s.state.NativeSourceTurn.Events.Current != e {
		t.Fatal("accepted or consumed a malformed foreign slot")
	}
}
