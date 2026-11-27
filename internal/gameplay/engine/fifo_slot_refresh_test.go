package engine

import "testing"

// A changed Work shell is not a write to the slot's historical goals. The
// certificate must keep its own goal records, not borrow the live slice.
func TestSlotRefreshSeparatesGoalsAndWork(t *testing.T) {
	s, err := copyOwnedStateFields(establishedSlotState(t))
	if err != nil {
		t.Fatal(err)
	}
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var c schedulerSlotCertificates
	refresh := func() {
		t.Helper()
		old := c.world
		c.refresh(slotValidationInputs(s), r)
		if c.world == nil || old == c.world {
			t.Fatal("refresh declined")
		}
	}
	refresh()
	for i := range s.NativeSourceTurn.Scheduler.Slots {
		live := &s.NativeSourceTurn.Scheduler.Slots[i]
		if len(live.Goals) == 0 || live.Work == nil {
			continue
		}
		first := c.world.NativeSourceTurn.Scheduler.Slots[i]
		live.Work.TotalAgents++
		refresh()
		second := c.world.NativeSourceTurn.Scheduler.Slots[i]
		if &first.Goals[0] != &second.Goals[0] || &live.Goals[0] == &second.Goals[0] || second.Work == first.Work || second.Work == live.Work || second.Work.TotalAgents != live.Work.TotalAgents {
			t.Fatal("Work refresh recopied or borrowed goals, or failed to freeze changed Work")
		}
		live.Goals[0].Sequence++
		refresh()
		third := c.world.NativeSourceTurn.Scheduler.Slots[i]
		if third.Work != second.Work || &third.Goals[0] == &second.Goals[0] || &third.Goals[0] == &live.Goals[0] || third.Goals[0].Sequence != live.Goals[0].Sequence {
			t.Fatal("goal refresh recopied or borrowed Work, or failed to freeze changed goal")
		}
		live.Work.GoalRemovals = []NativeSourceGoalRemoval{}
		refresh()
		fourth := c.world.NativeSourceTurn.Scheduler.Slots[i]
		if fourth.Work.GoalRemovals != nil || c.missing&(1<<i) == 0 {
			t.Fatal("a partially normalized Work row inherited the slot's validation")
		}
		return
	}
	t.Fatal("no active goal slot")
}
