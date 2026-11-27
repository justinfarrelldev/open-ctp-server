package engine

import (
	"context"
	"encoding/json"
	"fmt"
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
		oldArchive := w.HumanSortHistory[0]
		h, err := oldArchive.Read()
		if err != nil {
			t.Fatal(err)
		}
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
			{"predecessor bytes", func() func() {
				return editMatchingFixture(t, w.MatchingHistory[0], func(p *NativeSourceMatchingPass) { flipPassByte(&p.Checkpoint, 0) })
			}},
			{"sort bytes and invalid strategy", func() func() {
				flipPassByte(&h.Checkpoint, 0)
				h.Provenance.Strategy.Base += "x"
				w.HumanSortHistory[0] = mustArchiveSort(t, h)
				return func() {
					flipPassByte(&h.Checkpoint, 0)
					h.Provenance.Strategy.Base = h.Provenance.Strategy.Base[:len(h.Provenance.Strategy.Base)-1]
					w.HumanSortHistory[0] = oldArchive
				}
			}},
			{"changed retained goal", func() func() {
				h.Provenance.Goals[0].Sequence++
				w.HumanSortHistory[0] = mustArchiveSort(t, h)
				return func() { h.Provenance.Goals[0].Sequence--; w.HumanSortHistory[0] = oldArchive }
			}},
			{"changed successor", func() func() {
				return editMatchingFixture(t, w.MatchingHistory[1], func(p *NativeSourceMatchingPass) { flipPassByte(&p.Checkpoint, 0) })
			}},
			{"new removal", func() func() {
				old := w.GoalRemovals
				w.GoalRemovals = append(w.GoalRemovals, NativeSourceGoalRemoval{PreviousDigest: h.PreviousDigest})
				return func() { w.GoalRemovals = old }
			}},
			{"incursion namespace before invalid successor", func() func() {
				row := nativeDiplomaticParticipantFor(&s, a)
				before := row.NativeIdentityHash
				row.NativeIdentityHash += "x"
				undo := editMatchingFixture(t, w.MatchingHistory[1], func(p *NativeSourceMatchingPass) { p.Callback.CallbackOrdinal++ })
				return func() { row.NativeIdentityHash = before; undo() }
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
			flipPassByte(&w.HumanSort.Checkpoint, 0)
			defer func() { flipPassByte(&w.HumanSort.Checkpoint, 0) }()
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

// Re-issue just the three checkpoints of this closed transition under the
// second game's identity. No current Sort or unrelated history is admitted.
func TestArchivedHumanSortWindowReplacement(t *testing.T) {
	var window archivedHumanSortCache
	type game struct {
		scan func(*archivedHumanSortCache) error
		next *ArchivedMatchingPass
	}
	var games [2]game
	for k := range games {
		s := establishedSlotState(t)
		r, err := runtimeRulesForState(s)
		if err != nil {
			t.Fatal(err)
		}
		if k != 0 {
			s = forkSchedulerWindowGame(t, s)
		}
		for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
			w := slot.Work
			if w == nil || len(w.HumanSortHistory) == 0 {
				continue
			}
			links, err := nativeSourceHumanSortHistoryLinks(w)
			if err != nil {
				t.Fatal(err)
			}
			link := links[0]
			a := link.sorted.Callback.Actor
			if k != 0 {
				reissueArchivedHumanSortLink(t, s.AIControl.GameID, w)
			}
			assertMatchingFixtureWire(t, w.MatchingHistory)
			games[k] = game{func(c *archivedHumanSortCache) error {
				links, err := nativeSourceHumanSortHistoryLinks(w)
				if err != nil {
					return err
				}
				return c.validate(newNativeSchedulerReferenceValidator(s, a, r), w, links[0])
			}, w.MatchingHistory[1]}
			break
		}
		g := games[k]
		if g.scan == nil {
			t.Fatal("missing archived transition")
		}
		if err := g.scan(nil); err != nil {
			t.Fatal(err)
		}
		if err := g.scan(&window); err != nil {
			t.Fatal(err)
		}
		if receipt := window.recent.Load(); receipt == nil || receipt.identity.GameID != s.AIControl.GameID {
			t.Fatal("missing replacement receipt")
		}
	}
	for k, g := range games {
		t.Run(fmt.Sprint(k), func(t *testing.T) {
			t.Parallel()
			for range 3 {
				if err := g.scan(&window); err != nil {
					t.Fatal(err)
				}
				undo := editMatchingFixture(t, g.next, func(p *NativeSourceMatchingPass) { flipPassByte(&p.Checkpoint, 0) })
				want, got := g.scan(nil), g.scan(&window)
				undo()
				if want == nil || got == nil || got.Error() != want.Error() {
					t.Fatalf("cached=%v uncached=%v", got, want)
				}
			}
		})
	}
}

func reissueArchivedHumanSortLink(t *testing.T, gameID int64, w *NativeSourceSchedulerWork) {
	t.Helper()
	read := func(raw []byte) nativeSourceHumanAllocation {
		var cp nativeSourceHumanAllocation
		if err := json.Unmarshal(raw, &cp); err != nil {
			t.Fatal(err)
		}
		cp.Identity.GameID = gameID
		return cp
	}
	for _, handle := range w.MatchingHistory[:2] {
		editMatchingFixture(t, handle, func(p *NativeSourceMatchingPass) {
			cp := read(p.Checkpoint.bytes())
			reissued, err := newNativeSourceHumanMatching(context.Background(), cp.Identity, cp.Input, p.Callback)
			if err != nil {
				t.Fatal(err)
			}
			p.Checkpoint, p.Digest = reissued.Checkpoint, reissued.Digest
		})
	}
	h, err := w.HumanSortHistory[0].Read()
	if err != nil {
		t.Fatal(err)
	}
	cp := read(h.Checkpoint.bytes())
	sort, err := newNativeSourceHumanSort(context.Background(), cp.Identity, cp.Input, h.Callback, w.MatchingHistory[0].borrow().Digest)
	if err != nil {
		t.Fatal(err)
	}
	h.Checkpoint, h.Digest, h.PreviousDigest = sort.Checkpoint, sort.Digest, sort.PreviousDigest
	w.HumanSortHistory[0] = mustArchiveSort(t, h)
	// Keep the structural join from the successor to the current Sort;
	// validation below still exercises only the archived transition.
	w.HumanSort.PreviousDigest = w.MatchingHistory[1].borrow().Digest
}
