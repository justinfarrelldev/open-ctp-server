package engine

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"testing"
	"time"
)

func newTestMatchingWindows() closedMatchingWindows {
	return closedMatchingWindows{new(closedMoveWindow), new(closedMoveWindow), new(archivedHumanSortCache)}
}

func TestClosedMatchingPG97(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	measure := func(windows closedMatchingWindows) float64 {
		run := func() {
			s.Revision++
			for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
				w := slot.Work
				if w == nil || w.Matching == nil {
					continue
				}
				v := newNativeSchedulerReferenceValidator(s, w.Matching.Callback.Actor, r)
				if err := v.validateMatchingWithWindows(w, windows); err != nil {
					t.Fatal(err)
				}
			}
		}
		run()
		now := time.Now()
		alloc := testing.AllocsPerRun(20, run)
		t.Logf("PG97 matching %s/sweep %.0f allocs", time.Since(now)/21, alloc)
		return alloc
	}
	cold := measure(closedMatchingWindows{})
	warm := measure(newTestMatchingWindows())
	if warm >= cold*0.9 {
		t.Fatalf("closed matches still replayed: %.0f vs %.0f allocations", warm, cold)
	}
}

func TestClosedMatchingLiveJoins(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	windows := newTestMatchingWindows()
	var human, mover *NativeSourceSchedulerSlot
	for i := range s.NativeSourceTurn.Scheduler.Slots {
		slot := &s.NativeSourceTurn.Scheduler.Slots[i]
		w := slot.Work
		if w == nil || w.Matching == nil {
			continue
		}
		if w.HumanSort != nil {
			human = slot
		}
		if w.Sort != nil && len(w.MatchingHistory) > 0 && w.MatchingHistory[len(w.MatchingHistory)-1].borrow().Move != nil {
			mover = slot
		}
	}
	if human == nil || mover == nil {
		t.Fatal("missing PG97 closed links")
	}
	run := func(slot *NativeSourceSchedulerSlot, window closedMatchingWindows) error {
		v := newNativeSchedulerReferenceValidator(s, slot.Work.Matching.Callback.Actor, r)
		return v.validateMatchingWithWindows(slot.Work, window)
	}
	for _, slot := range []*NativeSourceSchedulerSlot{human, mover} {
		if err := run(slot, windows); err != nil {
			t.Fatal(err)
		}
	}
	v := newNativeSchedulerReferenceValidator(s, mover.Work.Matching.Callback.Actor, r)
	cell := windows.current.cell(v, mover.Work.Matching)
	if cell == nil || cell.Load() == nil || cell.Load().sort == nil || windows.human.recent.Load() == nil {
		t.Fatal("did not admit completed move, sort and human edge")
	}
	check := func(t *testing.T, slot *NativeSourceSchedulerSlot, wantErr bool) {
		t.Helper()
		hot, cold := run(slot, windows), run(slot, closedMatchingWindows{})
		if (cold != nil) != wantErr || fmt.Sprint(hot) != fmt.Sprint(cold) {
			t.Fatalf("warm=%v cold=%v", hot, cold)
		}
	}
	h := human.Work.HumanSort
	w := mover.Work
	p := w.Matching
	t.Run("live goals", func(t *testing.T) {
		row := &human.Goals[0]
		row.Sequence++
		defer func() { row.Sequence-- }()
		check(t, human, true)
	})
	t.Run("historical fog before successor", func(t *testing.T) {
		f := &h.Provenance.Explored[0]
		old := f.PlayerID
		f.PlayerID = "foreign"
		defer func() { f.PlayerID = old }()
		check(t, human, true)
	})
	t.Run("cursor and checkpoint", func(t *testing.T) {
		a := h.Callback.Actor
		cursor := nationForID(&s, nationForPlayer(s, a)).NativeParticipant
		old := cursor.Invocation
		cursor.Invocation = 0
		original := h.Checkpoint
		b := original.bytes()
		b[0] ^= 1
		h.Checkpoint = freezePassCheckpoint(b)
		defer func() { cursor.Invocation = old; h.Checkpoint = original }()
		check(t, human, true)
	})
	t.Run("unrelated live fog", func(t *testing.T) { old := s.Fog; s.Fog = nil; defer func() { s.Fog = old }(); check(t, human, false) })
	t.Run("waiting human Sort needs the actual queue", func(t *testing.T) {
		w := human.Work
		history, matched := w.MatchingHistory, w.Matching
		w.Matching = cloneNativeSourceMatchingPass(history[len(history)-1].borrow())
		w.MatchingHistory = history[:len(history)-1]
		defer func() { w.MatchingHistory, w.Matching = history, matched }()
		q := s.NativeSourceTurn.Events
		current, queue := q.Current, q.Queue
		q.Current, q.Queue = nil, nil
		defer func() { q.Current, q.Queue = current, queue }()
		check(t, human, true)
	})
	t.Run("signed zero numeric witness", func(t *testing.T) {
		for _, g := range h.Provenance.Goals {
			if e := g.Evaluation.Explore; e != nil && e.NeededWitness.Attack == 0 {
				old := e.NeededWitness.Attack
				e.NeededWitness.Attack = math.Copysign(0, -1)
				defer func() { e.NeededWitness.Attack = old }()
				// A non-background context disables the lower observed-bid
				// and allocation caches as well as the closed-edge proof.
				cold := newNativeSchedulerReferenceValidator(s, h.Callback.Actor, r)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if _, err := cold.humanSort(ctx, human.Work); err != nil {
					t.Fatal(err)
				}
				check(t, human, false)
				return
			}
		}
		t.Fatal("no witness")
	})
	t.Run("signed zero in checkpoint bytes", func(t *testing.T) {
		old := p.Checkpoint
		p.Checkpoint = freezePassCheckpoint(bytes.Replace(old.bytes(), []byte(`"Attack":0,`), []byte(`"Attack":-0,`), 1))
		defer func() { p.Checkpoint = old }()
		if old == p.Checkpoint {
			t.Fatal("missing canonical zero")
		}
		check(t, mover, true)
	})
	t.Run("move serial frontier", func(t *testing.T) {
		q := s.NativeSourceTurn.Events
		old := q.NextSerial
		q.NextSerial = p.Move.UnitsSerial
		defer func() { q.NextSerial = old }()
		check(t, mover, true)
	})
	t.Run("earlier removal before sort", func(t *testing.T) {
		old := w.GoalRemovals
		w.GoalRemovals = append(w.GoalRemovals, NativeSourceGoalRemoval{})
		before := w.Sort.Checkpoint
		b := before.value().bytes()
		b[0] ^= 1
		w.Sort.Checkpoint = freezeSortCheckpoint(b)
		defer func() { w.GoalRemovals = old; w.Sort.Checkpoint = before }()
		check(t, mover, true)
	})
	t.Run("unused Sort subject is not retained", func(t *testing.T) {
		old := w.Sort.Callback.SubjectID
		w.Sort.Callback.SubjectID = string(bytes.Repeat([]byte{'x'}, 2<<20))
		defer func() { w.Sort.Callback.SubjectID = old }()
		check(t, mover, true)
		// Bound retention at the receipt builder itself, even when a later
		// live join would reject this work (as on this captured frontier).
		read := nativeMatchingWorkValidation{work: w, lastClosedMove: cell.Load().sort.predecessor}
		if read.closedSortPredecessor() != nil {
			t.Fatal("unbounded subject eligible for retention")
		}
	})
	t.Run("sort binds predecessor", func(t *testing.T) {
		old := w.Sort.PreviousDigest
		w.Sort.PreviousDigest = "other"
		defer func() { w.Sort.PreviousDigest = old }()
		check(t, mover, true)
	})
	t.Run("pending order never closed", func(t *testing.T) {
		p.Move.Complete = false
		defer func() { p.Move.Complete = true }()
		if windows.current.cell(v, p) != nil {
			t.Fatal("pending move admitted")
		}
		check(t, mover, true)
	})
	t.Run("live committed count", func(t *testing.T) {
		w.CommittedAgents++
		defer func() { w.CommittedAgents-- }()
		check(t, mover, true)
	})
}

func TestClosedMatchingWindowReplacement(t *testing.T) {
	windows := newTestMatchingWindows()
	for i := range 2 {
		s := establishedSlotState(t)
		r, err := runtimeRulesForState(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
			w := slot.Work
			if w == nil || w.Matching == nil || w.Matching.Move == nil || w.Sort == nil {
				continue
			}
			w.Matching.Move.CommandID += fmt.Sprint(i)
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				for range 4 {
					v := newNativeSchedulerReferenceValidator(s, w.Matching.Callback.Actor, r)
					if err := v.validateMatchingWithWindows(w, windows); err != nil {
						t.Fatal(err)
					}
					old := w.Matching.Move.Steps[3].FrameGeneration
					w.Matching.Move.Steps[3].FrameGeneration = 0
					v = newNativeSchedulerReferenceValidator(s, w.Matching.Callback.Actor, r)
					cold := newNativeSchedulerReferenceValidator(s, w.Matching.Callback.Actor, r)
					hotErr, coldErr := v.validateMatchingWithWindows(w, windows), cold.validateMatchingWithWindows(w, closedMatchingWindows{})
					w.Matching.Move.Steps[3].FrameGeneration = old
					if coldErr == nil || fmt.Sprint(hotErr) != fmt.Sprint(coldErr) {
						t.Fatalf("warm=%v cold=%v", hotErr, coldErr)
					}
				}
			})
			break
		}
	}
}
