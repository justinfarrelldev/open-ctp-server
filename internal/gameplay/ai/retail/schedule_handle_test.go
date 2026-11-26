package retail

import (
	"bytes"
	"context"
	"testing"
)

func TestScheduleHistoryScalarReads(t *testing.T) {
	s := newTestSchedule(t, completionFixture())
	for _, done := range []bool{false, true} {
		for _, pending := range []*ExecutionTask{nil, {}} {
			s.checkpoint.Done, s.checkpoint.Pending = done, pending
			if s.Finished() != (done && pending == nil) {
				t.Fatal("finished disagrees with checkpoint")
			}
		}
	}
	if n := testing.AllocsPerRun(20, func() {
		i := 0
		for id := range s.SquadIDs {
			if id != s.checkpoint.Input.Squads[i].ID {
				t.Fatal("squad order")
			}
			i++
		}
		if i == 0 || i != len(s.checkpoint.Input.Squads) {
			t.Fatal("squad count")
		}
	}); n != 0 {
		t.Fatalf("scalar iteration: %.0f allocations", n)
	}
	for range s.SquadIDs {
		break
	}
}

func TestOpenScheduleDoesNotCloneBeforeConsumer(t *testing.T) {
	ctx := context.Background()
	s := newTestSchedule(t, completionFixture())
	raw, hash, err := EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	id := scheduleIdentity()
	decode := func() *Schedule {
		got, err := OpenSchedule(ctx, raw, hash, id)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	a := decode()
	if alloc := testing.AllocsPerRun(15, func() { _ = decode() }); alloc > 2 {
		t.Fatalf("opening immutable handle allocated %.0f times", alloc)
	}
	cp := a.Checkpoint()
	cp.Input.Goals[0].ID = "detached"
	next, task, err := a.Next(ctx)
	if err != nil || task == nil {
		t.Fatal("missing task", err)
	}
	original := task.ID
	task.AgentIDs[0] = "detached"
	if _, err = next.Resolve(ctx, ExecutionOutcome{TaskID: original, Status: TaskComplete}); err != nil {
		t.Fatal(err)
	}
	for _, v := range []*Schedule{a, decode()} {
		again, h, e := EncodeSchedule(v)
		if e != nil || h != hash || !bytes.Equal(raw, again) {
			t.Fatal("opened or transitioned handle changed cached input", e)
		}
	}
	id.Pass++
	if _, err := OpenSchedule(ctx, raw, hash, id); err == nil {
		t.Fatal("accepted rebound identity")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := OpenSchedule(cancelled, raw, hash, s.checkpoint.Identity); err != context.Canceled {
		t.Fatalf("cancel: %v", err)
	}
}
