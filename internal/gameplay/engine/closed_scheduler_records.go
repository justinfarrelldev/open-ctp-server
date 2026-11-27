package engine

import (
	"reflect"
	"slices"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This declaration belongs to the handler, not to a decoded event kind.
type closedSlotWrites uint8

const (
	readSchedulerSlots closedSlotWrites = iota + 1
	writeActorSlot
)

func (s *nativeSourceResolutionSession) closedSlotIndex(writes closedSlotWrites) (int, bool) {
	if writes == readSchedulerSlots {
		return -1, true
	}
	if writes != writeActorSlot || s.state.NativeSourceTurn.Events.Current == nil || s.state.NativeSourceTurn.Events.Current.Actor != s.actor {
		return 0, false
	}
	// Some handlers select before the codec, others select again afterwards.
	// A repaired player ID could change which index the second lookup returns.
	for _, p := range s.state.Players {
		if !utf8.ValidString(p.ID) {
			return 0, false
		}
	}
	p, ok := playerByIDValue(*s.state, s.actor)
	if !ok || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
		return 0, false
	}
	return *p.NativeIndex, true
}

// Codec outputs that compare equal only because their archived row *values*
// match are insufficient here. Keep projection/size metadata and private
// sort geometry storage bound to the actual sealed record as well.
func sameClosedSlotRemainder(live, image *NativeSourceSchedulerSlot) bool {
	if a, b := live.Work, image.Work; a != nil && b != nil {
		if len(a.MatchingHistory) != len(b.MatchingHistory) {
			return false
		}
		for i, h := range a.MatchingHistory {
			p := b.MatchingHistory[i]
			if h != nil && (p == nil || h.record != p.record) {
				return false
			}
		}
		if a.HumanSort != nil && a.HumanSort.Provenance != nil && (b.HumanSort == nil || b.HumanSort.Provenance == nil || a.HumanSort.Provenance.Geometry != b.HumanSort.Provenance.Geometry) {
			return false
		}
	}
	a, b := *live, *image
	a.Goals, a.NewGoals, b.Goals, b.NewGoals = nil, nil, nil, nil
	return sameActorStorage(reflect.ValueOf(&a), reflect.ValueOf(&b))
}

// The input comparison used by the private Explore copier skips spare
// storage by design. A live loan must match the actual result's capacity
// and every element reachable through it, not just its codec inputs.
func sameClosedGoals(a, b []NativeSourceGoal) bool {
	if (a == nil) != (b == nil) || len(a) != len(b) || cap(a) != cap(b) {
		return false
	}
	a, b = a[:cap(a)], b[:cap(b)]
	for i := range a {
		g, other := &a[i], &b[i]
		if sameSimpleGoalInput(*g, *other) {
			x, y := g.Evaluation.Explore.Strategy.Overlays, other.Evaluation.Explore.Strategy.Overlays
			if cap(x) != cap(y) || !slices.Equal(x[len(x):cap(x)], y[len(y):cap(y)]) {
				return false
			}
		} else if !sameActorStorage(reflect.ValueOf(g), reflect.ValueOf(other)) {
			return false
		}
	}
	return true
}

type closedSlotLoan struct {
	goals, newGoals, whole bool
}

// The copier saw only misses. Hits were already compared in full, including
// spare elements, against a private fixed point. Test the remainder first: a
// normalized archive cannot seed an image, regardless of the goal rows.
func (loan closedSlotLoan) matchesCopy(live, copied *NativeSourceSchedulerSlot) bool {
	return sameClosedSlotRemainder(live, copied) &&
		(loan.goals || sameClosedGoals(live.Goals, copied.Goals)) &&
		(loan.newGoals || sameClosedGoals(live.NewGoals, copied.NewGoals))
}

func (loan closedSlotLoan) restoreGoals(dst, src *NativeSourceSchedulerSlot) {
	if loan.goals {
		dst.Goals = src.Goals
	}
	if loan.newGoals {
		dst.NewGoals = src.NewGoals
	}
}

// Lend only live read records. A fixed point is proved against a detached
// successful codec output, never a previous live header; misses and the
// selected slot go through the real turn copier at their normal nesting.
func (w *LockedActorWriter) closedSchedulerTurn(h *NativeSourceTurnState, selected int) (*NativeSourceTurnState, bool) {
	if h == nil || h.Scheduler == nil || len(h.Scheduler.Slots) != rules.OriginalMaxPlayers || !copyableSchedulerEnvelope(h) {
		return nil, false
	}
	input := *h
	scheduler := *h.Scheduler
	input.Scheduler = &scheduler
	slots := scheduler.Slots
	scheduler.Slots = make([]NativeSourceSchedulerSlot, 0, len(slots))
	var loans [rules.OriginalMaxPlayers]closedSlotLoan
	for i, slot := range slots {
		if image := w.slotImages[i]; i != selected && image != nil {
			loan := &loans[i]
			loan.goals = sameClosedGoals(slot.Goals, image.Goals)
			loan.newGoals = sameClosedGoals(slot.NewGoals, image.NewGoals)
			if loan.goals && loan.newGoals && sameClosedSlotRemainder(&slot, image) {
				loan.whole = true
				continue
			}
			// Both fields are required. Leave empty, non-null lists for the
			// real turn copier; the skipped lists already matched codec output.
			if loan.goals {
				slot.Goals = []NativeSourceGoal{}
			}
			if loan.newGoals {
				slot.NewGoals = []NativeSourceGoal{}
			}
		}
		scheduler.Slots = append(scheduler.Slots, slot)
	}
	out, ok, err := copyOwnedSchedulerTurn(reflect.ValueOf(&input))
	if !ok || err != nil {
		return nil, false
	}
	next := out.Interface().(*NativeSourceTurnState)
	copied := next.Scheduler.Slots
	next.Scheduler.Slots = make([]NativeSourceSchedulerSlot, len(slots))
	for i := range slots {
		loan := loans[i]
		if loan.whole {
			next.Scheduler.Slots[i] = slots[i]
			continue
		}
		record := copied[0]
		copied = copied[1:]
		if i != selected && loan.matchesCopy(&slots[i], &record) {
			// Renew only with detached storage; publish the live row instead.
			loan.restoreGoals(&record, w.slotImages[i])
			w.slotImages[i] = &record
			next.Scheduler.Slots[i] = slots[i]
		} else {
			loan.restoreGoals(&record, &slots[i])
			next.Scheduler.Slots[i] = record
		}
	}
	return next, true
}
