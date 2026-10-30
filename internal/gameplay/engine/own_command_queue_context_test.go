package engine

import (
	"context"
	"errors"
	"strconv"
	"testing"
)

type ownedQueueCancelContext struct {
	context.Context
	calls int
}

func (c *ownedQueueCancelContext) Err() error {
	c.calls++
	if c.calls >= 3 {
		return context.Canceled
	}
	return nil
}

func TestOwnCommandQueueCancellationInsideBoundedScanAndAmbiguousIDs(t *testing.T) {
	s, _ := InitializeAIOrdinaryBodyHistory(ordinaryBodyFixture())
	s, _ = InitializeAIEvidenceVerification(s)
	for n := 0; n < 600; n++ {
		s.Policy.Queue = append(s.Policy.Queue, TurnPolicyCommand{ActorID: "player-a", CommandID: strconv.Itoa(n)})
	}
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &ownedQueueCancelContext{Context: context.Background()}
	if snapshot, err := inspector.OwnCommandQueue(ctx, "player-a"); !errors.Is(err, context.Canceled) || snapshot != nil {
		t.Fatal("bounded loop published canceled snapshot", err)
	}
	for _, ids := range [][]string{{""}, {"same", "same"}} {
		s.Policy.Queue = nil
		for _, id := range ids {
			s.Policy.Queue = append(s.Policy.Queue, TurnPolicyCommand{ActorID: "player-a", CommandID: id})
		}
		inspector, _ = NewInspector(s)
		snapshot, err := inspector.OwnCommandQueue(context.Background(), "player-a")
		if err != nil || snapshot.Complete || snapshot.CommandIDs != nil {
			t.Fatal("ambiguous IDs became complete/partial queue")
		}
	}
}
