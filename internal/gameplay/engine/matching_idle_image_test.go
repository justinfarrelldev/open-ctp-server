package engine

import "testing"

func TestMatchingCycleIssuesIdleImagesOnlyForInstalledRegistries(t *testing.T) {
	s := unrankedMatchingFixture(t)
	b := matchingCycleBranches{selected: 1}
	h, err := copyOwnedSourceTurnFields(s.state.NativeSourceTurn)
	if err != nil {
		t.Fatal(err)
	}
	writer := b.writerTurn(h)
	first := b.idleImage(writer.Scheduler)
	if first == nil {
		t.Fatal("writer failed to identify its immutable idle slots")
	}
	codec, err := b.renewTurn(writer)
	if err != nil {
		t.Fatal(err)
	}
	second := b.idleImage(codec.Scheduler)
	if !b.ready || second == nil || first == second {
		t.Fatal("writer/codec images conflated")
	}
	renewed := b.writerTurn(codec)
	if b.idleImage(renewed.Scheduler) != first || b.idleImage(cloneNativeSourceTurn(renewed).Scheduler) != nil || b.idleImage(writer.Scheduler) != nil {
		t.Fatal("receipt escaped or missed writer installation")
	}
}

func TestMatchingSelectedSlotSharesHistoricalExploreRun(t *testing.T) {
	state := establishedSlotState(t)
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	const selected = 1
	window := &schedulerExploreRows[selected]
	prior := window.recent.Swap(nil)
	defer window.recent.Store(prior)
	if err := validateParticipantAndFIFOSlots(state, r, selected); err != nil {
		t.Fatal(err)
	}
	if rows := window.recent.Load(); rows == nil || len(rows.rows) < 32 {
		t.Fatal("scoped slot replayed every Explore evaluation separately")
	}
	slot := state.NativeSourceTurn.Scheduler.Slots[selected]
	for i := len(slot.Goals) - 1; i >= 0; i-- {
		e := slot.Goals[i].Evaluation
		if e != nil && e.Explore != nil {
			e.Explore.Priority++
			cold := validateNativeSourceSchedulerWork(state, r)
			hot := validateParticipantAndFIFOSlots(state, r, selected)
			if hot == nil || cold == nil || hot.Error() != cold.Error() {
				t.Fatal(hot, cold)
			}
			return
		}
	}
	t.Fatal("missing Explore")
}
