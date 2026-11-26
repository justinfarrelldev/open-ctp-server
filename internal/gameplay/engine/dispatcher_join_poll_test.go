package engine

import (
	"context"
	"testing"
)

func checkBorrowedJoinPoll(t *testing.T, s *nativeSourceResolutionSession, want NativeSourceEventKind) {
	t.Helper()
	s.processing = false
	polls := 0
	s.ctx = directorPublicationPoll{context.Background(), func() error {
		polls++
		switch polls {
		case 1: // runInline ingress
		case 2: // first dispatch iteration replaces the session context only
			s.ctx = context.Background()
		default:
			return context.Canceled
		}
		return nil
	}}
	_, err := s.runInline()
	p := s.state.NativeSourceTurn.Events
	if err != context.Canceled || p.Current != nil || len(p.Queue) == 0 || p.Queue[0].Kind != want {
		t.Fatalf("polls=%d err=%v current=%v queue=%v, want cancellation before %s", polls, err, p.Current, p.Queue, want)
	}
}

func TestDispatcherPollBeforeJoinedEvent(t *testing.T) {
	t.Run("strategy", func(t *testing.T) {
		checkBorrowedJoinPoll(t, motivationRunCapture(t), NativeSourceEventNextStrategicState)
	})
	t.Run("matching", func(t *testing.T) {
		checkBorrowedJoinPoll(t, beginSchedulerCapture(t), NativeSourceEventProcessMatches)
	})
}
