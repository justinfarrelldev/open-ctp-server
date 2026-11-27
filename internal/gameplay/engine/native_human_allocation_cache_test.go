package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"strings"
	"testing"
)

func TestHumanSortCheckpointExactOwned(t *testing.T) {
	ctx := context.Background()
	id := retail.ScheduleIdentity{Pass: 19}
	var in retail.AllocationInput
	for i := 0; i < 750; i++ {
		in.Squads = append(in.Squads, retail.AllocationSquad{ID: fmt.Sprintf("squad-%d-%s", i, strings.Repeat("y", 100))})
	}
	s, e := newNativeSourceHumanSort(ctx, id, in, NativeSourceCallbackReference{}, "")
	if e != nil {
		t.Fatal(e)
	}
	run := func() {
		cp, e := decodeNativeSourceHumanSort(ctx, s, id)
		if e != nil || cp.Input.Squads[0].ID != in.Squads[0].ID {
			t.Fatal("lost exact result", e)
		}
		cp.Input.Squads[0].ID = "different"
	}
	run()
	n := testing.AllocsPerRun(3, run)
	observed := testing.AllocsPerRun(3, func() {
		read, err := readHumanSortInWindow(ctx, s, id, nil)
		if err != nil || read.replay.Input.Squads[0].ID != in.Squads[0].ID {
			t.Fatal(err)
		}
	})
	if observed != 0 {
		t.Fatalf("read-only Sort replay cloned the input: %.0f allocations", observed)
	}
	other := id
	other.Pass++
	for _, w := range []humanSortPassWindow{{18, 19}, {19, 20}} {
		if _, e := decodeHumanSortInWindow(ctx, s, id, &w); e == nil {
			t.Fatal("crossed live pass boundary", w)
		}
	}
	if cp, e := decodeHumanSortInWindow(ctx, s, other, &humanSortPassWindow{18, 20}); e != nil || cp.Identity != id {
		t.Fatal("missing retained pass", e)
	}
	if _, e := decodeNativeSourceHumanSort(ctx, s, other); e == nil {
		t.Fatal("wrong pass admitted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := decodeNativeSourceHumanSort(cancelled, s, id); e != context.Canceled {
		t.Fatal("ignored cancellation", e)
	}
	setPassByte(&s.Checkpoint, len(s.Checkpoint.raw)-1, '!')
	if _, e := decodeNativeSourceHumanSort(ctx, s, id); e == nil {
		t.Fatal("accepted modified bytes")
	}
	if n > 20 {
		t.Fatalf("re-decoded or sorted: %.0f allocations", n)
	}
}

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
	if len(p.Checkpoint.raw) <= 64<<10 {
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
	setPassByte(&p.Checkpoint, len(p.Checkpoint.raw)-1, '!')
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
	original := p.Checkpoint.bytes()
	p.Checkpoint = freezePassCheckpoint(append(append([]byte(nil), original...), ' '))
	if _, e := decodeNativeSourceHumanMatching(ctx, p, id); e == nil {
		t.Fatal("trusted digest without matching bytes")
	}
	p.Checkpoint = freezePassCheckpoint(original)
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
