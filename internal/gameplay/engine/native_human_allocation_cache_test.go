package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"strings"
	"testing"
)

func TestRepeatedHugeHumanAllocationReplayWork(t *testing.T) {
	var in retail.AllocationInput
	for i := 0; i < 750; i++ {
		in.Squads = append(in.Squads, retail.AllocationSquad{ID: fmt.Sprintf("squad-%d-%s", i, strings.Repeat("x", 100))})
	}
	ctx := context.Background()
	id := retail.ScheduleIdentity{GameID: 301}
	p, err := newNativeSourceHumanMatching(ctx, id, in, NativeSourceCallbackReference{})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Checkpoint) <= 64<<10 {
		t.Fatal("test requires large checkpoint")
	}
	run := func() {
		cp, err := decodeNativeSourceHumanMatching(ctx, p, id)
		if err != nil || cp.Input.Squads[0].ID != in.Squads[0].ID {
			t.Fatal("invalid replay", err)
		}
		cp.Input.Squads[0].ID = "different"
	}
	if n := testing.AllocsPerRun(5, run); n > 20 {
		t.Fatalf("large warm checkpoint: %.0f allocations", n)
	}
	p.Checkpoint[len(p.Checkpoint)-1] = '!'
	if _, err := decodeNativeSourceHumanMatching(ctx, p, id); err == nil {
		t.Fatal("accepted edited large checkpoint")
	}
}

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
