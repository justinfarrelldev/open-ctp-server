package engine

import (
	"context"
	"testing"
)

func TestLockedVisionCompletionDoesNotReopenAtAgreementsEntry(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	s.sources.actorWriter = new(LockedActorWriter)
	a := openClosedDispatchAdmission(context.Background(), s)
	if err := a.validateChangedWorld(*s.state, s.runtime); err != nil {
		t.Fatal(err)
	}
	old := s.sources.actorWriter.slots.world
	if old == nil {
		t.Fatal("missing initial certificate")
	}
	s.processing = false
	_, err := s.runInline()
	// This fixture lacks the legacy agreement inputs. Both vision events must
	// be published; entry must still check its own inputs before its candidate.
	q := s.state.NativeSourceTurn.Events
	if err != ErrNativeSourceTurnCallbacksUnavailable || q.Current != nil || q.Consumed != 2 || len(q.Queue) != 1 || q.Queue[0].Kind != NativeSourceEventBeginAgreements {
		t.Fatal(err, q)
	}
	if s.sources.actorWriter.slots.world != old {
		t.Fatal("reopened raw FIFO after validated vision completion")
	}
}

func TestLockedFIFOCompletionRequiresSameClosedSuccessor(t *testing.T) {
	for _, boundary := range []string{"one shot", "different head", "session", "world", "turn", "runtime", "writer", "escape", "borrowed dispatch"} {
		t.Run(boundary, func(t *testing.T) {
			s := nativeSourceVisionQueue(t)
			s.sources.actorWriter = new(LockedActorWriter)
			owner := openClosedDispatchAdmission(s.ctx, s)
			if err := s.runUnitVisionEvents(); err != nil {
				t.Fatal(err)
			}
			kind := NativeSourceEventBeginAgreements
			if boundary == "different head" {
				kind = NativeSourceEventMoveUnits
			}
			completed := owner.afterPublishedFIFO(kind)
			ctx := s.ctx
			switch boundary {
			case "session":
				other := *s
				s = &other
			case "world":
				other := *s.state
				s.state = &other
			case "turn":
				other := *s.state.NativeSourceTurn
				s.state.NativeSourceTurn = &other
			case "runtime":
				other := *s.runtime
				s.runtime = &other
			case "writer":
				s.sources.actorWriter = new(LockedActorWriter)
			case "escape":
				s.sources.disableTileSharing()
			case "borrowed dispatch":
				ctx = context.WithValue(ctx, struct{}{}, 1)
			}
			next := openClosedDispatchAdmission(ctx, s)
			if got := completed.take(next, s.state); got != (boundary == "one shot") {
				t.Fatalf("transferred=%t", got)
			}
			retry := next
			if boundary == "borrowed dispatch" {
				// Rejecting the borrowed reader also spends the receipt. Retry
				// on a reader that would qualify if the proof had survived.
				retry = openClosedDispatchAdmission(context.Background(), s)
				if !retry.ownsSlotRead() {
					t.Fatal("retry must be eligible")
				}
			}
			if completed.take(retry, s.state) {
				t.Fatal("used completion twice")
			}
			// Now there is no proof, even with the very same finished scheduler.
			// Ingress must not hide clocks that entry overwrites or invert their
			// first-error position with a later bad participant cursor.
			h := s.state.NativeSourceTurn
			if boundary == "world" {
				h.EnteredRevision = s.state.Revision + 1
			} else {
				h.EnteredSequence = s.state.EventSequence + 1
			}
			n := nationForID(s.state, nationForPlayer(*s.state, s.actor))
			n.NativeParticipant.Invocation = 0
			want := beginNativeSourceEvent(s.state, s)
			s.dispatchAdmission = next
			got := s.beginAfterPrivateWriter(s.state, ctx, h)
			if want == nil || got == nil || got.Error() != want.Error() || s.state.NativeSourceTurn != h || h.Events.Current != nil {
				t.Fatalf("consumed dirty input: got %v, cold %v", got, want)
			}
		})
	}
}

func TestLockedVisionCompletionBorrowedPollRechecksDirtyHeader(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	s.processing = false
	s.sources.actorWriter = new(LockedActorWriter)
	var dirty *NativeSourceTurnState
	s.ctx = directorPublicationPoll{context.Background(), func() error {
		h := s.state.NativeSourceTurn
		if dirty == nil && h.Events.Current == nil && h.Events.Consumed == 2 {
			dirty = h
			dirty.EnteredSequence = s.state.EventSequence + 1
			s.ctx = context.Background()
		}
		return nil
	}}
	_, err := s.runInline()
	want := validateNativeSourceTurn(*s.state, s.runtime)
	if dirty == nil || s.state.NativeSourceTurn != dirty || want == nil || err == nil || err.Error() != want.Error() {
		t.Fatalf("borrowed poll hid dirty input: got %v, cold %v", err, want)
	}
}
