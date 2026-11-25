package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestRepeatedHumanAllocationReplayWork(t *testing.T) {
	ctx := context.Background()
	id := retail.ScheduleIdentity{}
	p, e := newNativeSourceHumanMatching(ctx, id, retail.AllocationInput{Squads: []retail.AllocationSquad{{ID: "s"}}}, NativeSourceCallbackReference{})
	if e != nil {
		t.Fatal(e)
	}
	run := func() {
		cp, e := decodeNativeSourceHumanMatching(ctx, p, id)
		if e != nil || cp.Input.Squads[0].ID != "s" {
			t.Fatal(cp, e)
		}
		cp.Input.Squads[0].ID = "mutated"
	}
	run()
	if n := testing.AllocsPerRun(10, run); n > 10 {
		t.Fatalf("unchanged allocation replay allocated %.0f times", n)
	}
	original := p.Checkpoint
	p.Checkpoint = append(append([]byte(nil), original...), ' ')
	if _, e := decodeNativeSourceHumanMatching(ctx, p, id); e == nil {
		t.Fatal("trusted digest without matching bytes")
	}
	p.Checkpoint = original
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := decodeNativeSourceHumanMatching(cancelled, p, id); e != context.Canceled {
		t.Fatalf("lost cancellation: %v", e)
	}
	p.Digest = "bad"
	if _, e := decodeNativeSourceHumanMatching(ctx, p, id); e == nil {
		t.Fatal("lost digest binding")
	}
}
