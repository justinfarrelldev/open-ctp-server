package retail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func checkpointHash(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

// Purpose: CTP2 saves scheduler/goal/squad state, but raw pointers/list iterators
// are not a portable server protocol. Version and actor/game/rules/catalog/turn
// binding are required adaptations. Every pending task resumes with the same ID,
// committed order, cursor and subsequent source transitions; no RNG is consumed.
func TestRepeatedPureScheduleDecodeOwnsCheckpoint(t *testing.T) {
	s := newTestSchedule(t, completionFixture())
	raw, hash, err := EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	run := func() {
		replayed, err := DecodeSchedule(context.Background(), raw, hash, scheduleIdentity())
		if err != nil {
			t.Fatal(err)
		}
		if replayed.checkpoint.Input.Goals[0].ID != s.checkpoint.Input.Goals[0].ID {
			t.Fatal("aliased replay")
		}
		replayed.checkpoint.Input.Goals[0].ID = "mutated"
	}
	run()
	if n := testing.AllocsPerRun(5, run); n > 25 {
		t.Fatalf("exact background checkpoint replay allocated %.0f times", n)
	}
}

func TestDecodeScheduleCheckpointTransfersOnlyPrivateRead(t *testing.T) {
	s := newTestSchedule(t, completionFixture())
	raw, hash, err := EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	id := s.checkpoint.Identity
	check := func(direct bool) {
		var cp ScheduleCheckpoint
		var err error
		if direct {
			cp, err = DecodeScheduleCheckpoint(context.Background(), raw, hash, id)
		} else {
			var old *Schedule
			old, err = DecodeSchedule(context.Background(), raw, hash, id)
			if err == nil {
				cp = old.Checkpoint()
			}
		}
		if err != nil || !reflect.DeepEqual(cp, s.Checkpoint()) {
			t.Fatal("changed checkpoint", err)
		}
		cp.Input.Goals[0].ID = "mutated"
	}
	check(true)
	old := testing.AllocsPerRun(10, func() { check(false) })
	direct := testing.AllocsPerRun(10, func() { check(true) })
	t.Logf("direct %.0f vs decode+copy %.0f allocations", direct, old)
	if direct >= old {
		t.Fatal("copied private result twice")
	}
	id.Pass++
	if _, err := DecodeScheduleCheckpoint(context.Background(), raw, hash, id); err == nil {
		t.Fatal("accepted rebound pass")
	}
}

func TestScheduleCheckpointEveryTaskBoundary(t *testing.T) {
	run := func(restart bool) (ScheduleCheckpoint, []ExecutionTask) {
		s := newTestSchedule(t, allocationFixture())
		var trace []ExecutionTask
		for i := 0; i < 8; i++ {
			var task *ExecutionTask
			s, task = nextTask(t, s)
			if restart {
				raw, hash, err := EncodeSchedule(s)
				if err != nil {
					t.Fatal(err)
				}
				s, err = DecodeSchedule(context.Background(), raw, hash, scheduleIdentity())
				if err != nil {
					t.Fatal(err)
				}
			}
			if task == nil {
				return s.Checkpoint(), trace
			}
			trace = append(trace, *task)
			status := TaskInProgress
			if i == 0 {
				status = TaskFailed
			}
			s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: status})
			if restart {
				raw, hash, err := EncodeSchedule(s)
				if err != nil {
					t.Fatal(err)
				}
				s, err = DecodeSchedule(context.Background(), raw, hash, scheduleIdentity())
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		t.Fatal("scheduler failed to terminate")
		return ScheduleCheckpoint{}, nil
	}
	want, wantTrace := run(false)
	got, trace := run(true)
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(trace, wantTrace) {
		t.Fatalf("restart changed trace=%+v want=%+v", trace, wantTrace)
	}
}

// Purpose: checkpoints must also survive graph-changing transport insertion
// and completion/removal, not just fixed-list IN_PROGRESS transitions.
func TestScheduleCheckpointDynamicTransportAndCompletion(t *testing.T) {
	resume := func(s *Schedule) *Schedule {
		raw, hash, err := EncodeSchedule(s)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeSchedule(context.Background(), raw, hash, scheduleIdentity())
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(s.Checkpoint(), decoded.Checkpoint()) {
			t.Fatal("dynamic graph changed after decode")
		}
		return decoded
	}
	s, task := nextTask(t, newTestSchedule(t, transportFixture()))
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskNeedsTransport, Needed: &Strength{Agents: 1, Attack: 1, Transport: 2}, TransportBids: []AllocationBid{{GoalID: "high", AgentID: "ship-1", Value: 200}}})
	s = resume(s)
	s, task = nextTask(t, s)
	s = resume(s)
	s = applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskComplete, RemoveGoal: true})
	s = resume(s)
	s, task = nextTask(t, s)
	if task != nil || !s.Checkpoint().Done {
		t.Fatal("removed complete graph did not terminate")
	}
	_ = resume(s)
}

func TestScheduleCheckpointIdentityAndStrictEncoding(t *testing.T) {
	// Purpose: a checksum identifies bytes, not permission. Explicit expected
	// identity prevents loading an otherwise valid scheduler into another actor,
	// game, turn or policy/rules pin. Unknown/noncanonical/trailing data fails closed.
	s, _ := nextTask(t, newTestSchedule(t, allocationFixture()))
	raw, hash, err := EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	if hash != checkpointHash(raw) {
		t.Fatal("content digest mismatch")
	}
	for _, mutate := range []func(*ScheduleIdentity){func(i *ScheduleIdentity) { i.GameID++ }, func(i *ScheduleIdentity) { i.PlayerID = "other" }, func(i *ScheduleIdentity) { i.Turn++ }, func(i *ScheduleIdentity) { i.RulesVersion = "other" }, func(i *ScheduleIdentity) { i.RulesHash = strings.Repeat("c", 64) }, func(i *ScheduleIdentity) { i.AIHash = strings.Repeat("d", 64) }} {
		expected := scheduleIdentity()
		mutate(&expected)
		if _, err := DecodeSchedule(context.Background(), raw, hash, expected); err == nil {
			t.Fatal("cross-identity checkpoint accepted")
		}
	}
	for _, bad := range [][]byte{append(append([]byte(nil), raw...), '\n'), append(append([]byte(nil), raw...), []byte("{}")...), bytes.Replace(raw, []byte(`"schema":`), []byte(`"unexpected":0,"schema":`), 1)} {
		if _, err := DecodeSchedule(context.Background(), bad, checkpointHash(bad), scheduleIdentity()); err == nil {
			t.Fatal("noncanonical/unknown encoding accepted")
		}
	}
	if _, err := DecodeSchedule(context.Background(), raw, strings.Repeat("0", 64), scheduleIdentity()); err == nil {
		t.Fatal("wrong byte digest accepted")
	}
	if _, err := DecodeSchedule(context.Background(), bytes.Repeat([]byte(" "), MaxScheduleCheckpointBytes+1), strings.Repeat("0", 64), scheduleIdentity()); err == nil {
		t.Fatal("oversized checkpoint accepted")
	}
}

func TestScheduleCheckpointCorruptGraphIsNotACompletedTurn(t *testing.T) {
	// Purpose: valid JSON/digests cannot certify scheduler invariants. Validate
	// cursor, pending task, duplicate commitments, plan/agent membership, immutable
	// source identity, demand and terminal state instead of accepting dangling links.
	s, _ := nextTask(t, newTestSchedule(t, allocationFixture()))
	for _, mutate := range []func(*ScheduleCheckpoint){
		func(c *ScheduleCheckpoint) { c.Schema = "future" }, func(c *ScheduleCheckpoint) { c.Cursor = -1 }, func(c *ScheduleCheckpoint) { c.Cursor = len(c.Allocation.Plans) + 1 },
		func(c *ScheduleCheckpoint) { c.Pending.ID = "forged" }, func(c *ScheduleCheckpoint) { c.Pending.AgentIDs[0] = "foreign" },
		func(c *ScheduleCheckpoint) {
			c.Allocation.Committed = append(c.Allocation.Committed, c.Allocation.Committed[0])
		},
		func(c *ScheduleCheckpoint) { c.Allocation.Plans[0].Bids[0].AgentID = "foreign" },
		func(c *ScheduleCheckpoint) { c.Allocation.Plans = append(c.Allocation.Plans, c.Allocation.Plans[0]) },
		func(c *ScheduleCheckpoint) { c.Done = true }, func(c *ScheduleCheckpoint) { c.Serial = 0 },
		func(c *ScheduleCheckpoint) { c.Input.Squads[0].Agents[0].ID = "foreign" },
	} {
		cp := s.Checkpoint()
		mutate(&cp)
		raw, err := json.Marshal(cp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeSchedule(context.Background(), raw, checkpointHash(raw), scheduleIdentity()); err == nil {
			t.Fatalf("corrupt checkpoint accepted=%s", raw)
		}
	}
}

// Purpose: graph reconstruction must validate original goal-limit arithmetic
// and strategy/type closure, not merely resolve IDs. Ordinary plans require the
// goal class; only transport recruitment may bypass it. Raw priorities have
// already passed Compute_Raw_Priority's bounds before entering this protocol.
func TestScheduleCheckpointRevalidatesStrategyBudgetAndClasses(t *testing.T) {
	s, _ := nextTask(t, newTestSchedule(t, allocationFixture()))
	for _, tc := range []struct {
		name   string
		mutate func(*ScheduleCheckpoint)
	}{
		{"budget-overflow", func(c *ScheduleCheckpoint) { c.Input.Budgets[0].MaxEval = 1e100 }},
		{"budget-duplicate", func(c *ScheduleCheckpoint) { c.Input.Budgets = append(c.Input.Budgets, c.Input.Budgets[0]) }},
		{"missing-strategy-type", func(c *ScheduleCheckpoint) { c.Input.Budgets[0].GoalID = "other" }},
		{"incompatible-class", func(c *ScheduleCheckpoint) { c.Input.Goals[0].RequiredClass = ClassDefend }},
		{"priority-outside-source-bound", func(c *ScheduleCheckpoint) { c.Input.Goals[0].Priority = MaxUtility + 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cp := s.Checkpoint()
			tc.mutate(&cp)
			raw, err := json.Marshal(cp)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeSchedule(context.Background(), raw, checkpointHash(raw), scheduleIdentity()); err == nil {
				t.Fatal("invalid strategy/class accepted")
			}
		})
	}
}

func TestScheduleIndependentResumeConcurrency(t *testing.T) {
	// Purpose: reusable encoded state is immutable; many independent resumptions
	// may not share changed commitments, pending arrays, cursor or receipt history.
	s, task := nextTask(t, newTestSchedule(t, allocationFixture()))
	raw, hash, err := EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	want := applyOutcome(t, s, ExecutionOutcome{TaskID: task.ID, Status: TaskFailed}).Checkpoint()
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resumed, err := DecodeSchedule(context.Background(), raw, hash, scheduleIdentity())
			if err != nil {
				t.Error(err)
				return
			}
			resolved, err := resumed.Resolve(context.Background(), ExecutionOutcome{TaskID: task.ID, Status: TaskFailed})
			if err != nil {
				t.Error(err)
				return
			}
			if !reflect.DeepEqual(resolved.Checkpoint(), want) {
				t.Error("independent resume changed source transition")
			}
		}()
	}
	wg.Wait()
}

// The rev97 Huge save contains 35 distinct large checkpoints. Sweep them
// in actor/history order, not just the last active player's schedule.
func TestDecodeScheduleLargeReplayWorkingSet(t *testing.T) {
	s := newTestSchedule(t, completionFixture())
	const count = 35
	var raws [count][]byte
	var hashes [count]string
	var ids [count]ScheduleIdentity
	s.checkpoint.Identity.RulesVersion = strings.Repeat("r", 192000)
	for i := range raws {
		s.checkpoint.Identity.Turn++
		ids[i] = s.checkpoint.Identity
		var err error
		raws[i], hashes[i], err = EncodeSchedule(s)
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		for i, raw := range raws {
			got, err := DecodeSchedule(context.Background(), raw, hashes[i], ids[i])
			if err != nil {
				t.Fatal(err)
			}
			if got.checkpoint.Input.Squads[0].Agents[0].ID != s.checkpoint.Input.Squads[0].Agents[0].ID {
				t.Fatal("shared mutable agent")
			}
			got.checkpoint.Input.Squads[0].Agents[0].ID = "mutated"
		}
	}
	if n := testing.AllocsPerRun(2, run); n > 25*float64(len(raws)) {
		t.Fatalf("large working-set replay allocated %.0f times per sweep", n)
	}
	raw, hash, id := raws[0], hashes[0], ids[0]
	wrong := id
	wrong.Turn++
	corrupt := bytes.Clone(raw)
	corrupt[0] = '!'
	for _, tc := range []struct {
		raw  []byte
		id   ScheduleIdentity
		want string
	}{
		{raw, wrong, "scheduler checkpoint schema/identity mismatch"},
		{corrupt, id, "scheduler checkpoint digest mismatch"},
		{corrupt, wrong, "scheduler checkpoint digest mismatch"},
	} {
		if _, err := DecodeSchedule(context.Background(), tc.raw, hash, tc.id); err == nil || err.Error() != tc.want {
			t.Fatalf("got %v, want %q", err, tc.want)
		}
	}
	ctx := &cancelAfterFirstCheck{Context: context.Background()}
	if _, err := DecodeSchedule(ctx, raw, hash, id); err != context.Canceled {
		t.Fatalf("live context lost inner cancellation: %v", err)
	}
}
