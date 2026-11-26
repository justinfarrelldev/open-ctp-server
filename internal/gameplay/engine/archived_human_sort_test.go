package engine

import (
	"context"
	"testing"
)

func TestArchivedHumanSortHistoryReplay(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil || len(w.HumanSortHistory) == 0 {
			continue
		}
		h := w.HumanSortHistory[0]
		a := h.Callback.Actor
		validate := func(cache *archivedHumanSortCache) error {
			v := nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(s, a, r), work: w}
			return v.validateHistoryWithCache(nil, cache)
		}
		var cache archivedHumanSortCache
		warm := testing.AllocsPerRun(5, func() {
			if err := validate(&cache); err != nil {
				t.Fatal(err)
			}
		})
		cold := testing.AllocsPerRun(5, func() {
			if err := validate(nil); err != nil {
				t.Fatal(err)
			}
		})
		t.Logf("archived history allocations: warm %.0f cold %.0f", warm, cold)
		links, err := nativeSourceHumanSortHistoryLinks(w)
		if err != nil {
			t.Fatal(err)
		}
		link := links[0]
		receipt := cache.recent.Load()
		// Neither a new revision nor removals for another predecessor change this edge.
		s.Revision++
		oldRemovals := w.GoalRemovals
		w.GoalRemovals = append(w.GoalRemovals, NativeSourceGoalRemoval{PreviousDigest: "different"})
		if !receipt.matches(newNativeSchedulerReferenceValidator(s, a, r), w, link) {
			t.Fatal("unchanged archive missed after revision advance")
		}
		s.Revision--
		w.GoalRemovals = oldRemovals

		for _, tc := range []struct {
			name   string
			change func() func()
		}{
			{"predecessor bytes", func() func() { b := w.MatchingHistory[0].Checkpoint; b[0] ^= 1; return func() { b[0] ^= 1 } }},
			{"sort bytes and invalid strategy", func() func() {
				h.Checkpoint[0] ^= 1
				h.Provenance.Strategy.Base += "x"
				return func() {
					h.Checkpoint[0] ^= 1
					h.Provenance.Strategy.Base = h.Provenance.Strategy.Base[:len(h.Provenance.Strategy.Base)-1]
				}
			}},
			{"changed retained goal", func() func() { h.Provenance.Goals[0].Sequence++; return func() { h.Provenance.Goals[0].Sequence-- } }},
			{"changed successor", func() func() { b := w.MatchingHistory[1].Checkpoint; b[0] ^= 1; return func() { b[0] ^= 1 } }},
			{"new removal", func() func() {
				old := w.GoalRemovals
				w.GoalRemovals = append(w.GoalRemovals, NativeSourceGoalRemoval{PreviousDigest: h.PreviousDigest})
				return func() { w.GoalRemovals = old }
			}},
			{"incursion namespace before invalid successor", func() func() {
				row := nativeDiplomaticParticipantFor(&s, a)
				before := row.NativeIdentityHash
				row.NativeIdentityHash += "x"
				link.next.Callback.CallbackOrdinal++
				return func() { row.NativeIdentityHash = before; link.next.Callback.CallbackOrdinal-- }
			}},
			{"original goals rebound", func() func() {
				old := w.LastGoalChanges
				w.LastGoalChanges = &h.Callback
				return func() { w.LastGoalChanges = old }
			}},
			{"historical frontier", func() func() {
				q := s.NativeSourceTurn.Events
				old := q.NextSerial
				q.NextSerial = link.next.Callback.EventSerial
				return func() { q.NextSerial = old }
			}},
			{"rebound game", func() func() {
				old := s.AIControl.GameID
				s.AIControl.GameID++
				return func() { s.AIControl.GameID = old }
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				undo := tc.change()
				defer undo()
				hot, cold := validate(&cache), validate(nil)
				if cold == nil || hot == nil || cold.Error() != hot.Error() {
					t.Fatalf("warm=%v cold=%v", hot, cold)
				}
			})
		}
		t.Run("current Sort is not archive evidence", func(t *testing.T) {
			w.HumanSort.Checkpoint[0] ^= 1
			defer func() { w.HumanSort.Checkpoint[0] ^= 1 }()
			if err := validate(&cache); err != nil {
				t.Fatalf("archive depended on current Sort body: %v", err)
			}
			_, want := newNativeSchedulerReferenceValidator(s, a, r).humanSort(context.Background(), w)
			got := validateNativeSourceMatchingWork(s, a, w, r)
			if want == nil || got == nil || want.Error() != got.Error() {
				t.Fatalf("current Sort: work=%v direct=%v", got, want)
			}
		})
		if warm > cold*0.85 {
			t.Fatalf("archived transition still replayed")
		}
		return
	}
	t.Fatal("missing archived Sort")
}
