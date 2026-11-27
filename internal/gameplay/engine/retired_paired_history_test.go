package engine

import "testing"

func TestRetiredPairedHistoryLiveJoins(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil || len(w.MatchingHistory) < 2 || w.MatchingHistory[0].borrow().Paired == nil {
			continue
		}
		first := w.MatchingHistory[0].borrow()
		actor := first.Callback.Actor
		v := func() *nativeMatchingWorkValidation {
			return &nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(s, actor, r), work: w}
		}
		var cache retiredFoundingCache
		if err := v().validateHistoryWithCache(&cache, nil); err != nil {
			t.Fatal(err)
		}
		prefix := retiredFoundingPrefix(w.MatchingHistory.rows())
		if n := cache.validatedPrefix(v(), prefix); n != 6 {
			t.Fatalf("replayed paired founder and five archived completions: reused %d", n)
		}
		for name, change := range map[string]func() func(){
			"revision": func() func() {
				old := s.Revision
				s.Revision = first.Paired.Revision - 1
				return func() { s.Revision = old }
			},
			"sequence": func() func() {
				old := s.EventSequence
				s.EventSequence = first.Paired.Sequence - 1
				return func() { s.EventSequence = old }
			},
			"move order": func() func() {
				return editMatchingFixture(t, w.MatchingHistory[0], func(p *NativeSourceMatchingPass) { p.Move.Steps[3].SubjectID += "x" })
			},
			"paired bytes": func() func() {
				return editMatchingFixture(t, w.MatchingHistory[0], func(p *NativeSourceMatchingPass) { p.Paired.FirstCheckpoint[0] ^= 1 })
			},
			"founder live again": func() func() {
				old := s.Units
				s.Units = append(s.Units, Unit{ID: first.Founding.Payload.UnitID})
				return func() { s.Units = old }
			},
		} {
			t.Run(name, func(t *testing.T) {
				undo := change()
				defer undo()
				cold := v().validateHistoryWithCache(nil, nil)
				warm := v().validateHistoryWithCache(&cache, nil)
				if cold == nil || warm == nil || warm.Error() != cold.Error() {
					t.Fatal(cold, warm)
				}
			})
		}
		return
	}
	t.Fatal("missing paired history")
}

func TestRetiredFoundingPrefixExcludesPendingPair(t *testing.T) {
	first := NativeSourceMatchingPass{Paired: &NativeSourcePairedMatch{}, Founding: &NativeSourceMatchedFounding{ClearConsumed: true, OrderConsumed: true}, Move: &NativeSourceMatchedMove{Complete: true, Steps: make([]NativeSourceCallbackReference, 4)}}
	history := []*NativeSourceMatchingPass{&first, {Completion: &NativeSourceMatchingCompletion{}}}
	if len(retiredFoundingPrefix(history)) != 2 {
		t.Fatal("closed pair not classified")
	}
	for _, edit := range []func(*NativeSourceMatchingPass){func(p *NativeSourceMatchingPass) { p.Move = nil }, func(p *NativeSourceMatchingPass) { p.Founding.OrderConsumed = false }, func(p *NativeSourceMatchingPass) { p.Move.Steps = p.Move.Steps[:3] }, func(p *NativeSourceMatchingPass) { p.NoActionTail = &NativeSourceMatchingNoActionTail{} }} {
		changed := cloneNativeSourceMatchingPass(&first)
		edit(changed)
		history[0] = changed
		if len(retiredFoundingPrefix(history)) != 0 {
			t.Fatal("pending pair included")
		}
	}
}
