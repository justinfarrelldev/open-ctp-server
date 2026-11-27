package engine

import (
	"context"
	"testing"
)

func BenchmarkCapturedReplayInputScan(b *testing.B) {
	s := capturedBatchState(b)
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	if err := validateNativeSourceSchedulerWork(s, r); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := validateNativeSourceSchedulerWork(s, r); err != nil {
			b.Fatal(err)
		}
	}
}

// Start without prepared goals: the current and archived replay consumers must
// actually populate the scan's static input, not merely accept a prepared key.
func TestCapturedMatchingPreparesRuleInputs(t *testing.T) {
	s := establishedSlotState(t)
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	program, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	var human, completion bool
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil || w.Matching == nil {
			continue
		}
		if w.HumanSort == nil && len(retiredFoundingPrefix(w.MatchingHistory.rows())) < 2 {
			continue
		}
		prep := &nativeExploreStaticPreparation{runtime: r, scanProgram: program, rulesHash: s.Rules.ContentHash}
		// World decoding can warm the process-wide receipts. Start this slot
		// cold so the test exercises policy preparation, not a receipt hit.
		windows := newTestMatchingWindows()
		run := func() error {
			refs := newNativeSchedulerReferenceValidator(s, w.Matching.Callback.Actor, r)
			refs.scanProgram = program
			refs.preparation = prep
			return refs.validateMatchingWithWindows(w, windows)
		}
		if err := run(); err != nil || prep.goalPolicies == nil {
			t.Fatalf("missing matching policies: %v", err)
		}
		if w.HumanSort != nil {
			human = true
			if prep.effective == nil || prep.goals == nil {
				t.Fatal("did not compose archived Sort strategy")
			}
			published, err := validateNativeSourceHumanSort(context.Background(), s, w.Matching.Callback.Actor, w, r)
			if err != nil || len(published.Input.Goals) == 0 {
				t.Fatal("missing writable Sort output", err)
			}
			published.Input.Goals[len(published.Input.Goals)-1].Priority++
			if err := run(); err != nil {
				t.Fatal("writable Sort output changed the retained input", err)
			}
			if len(w.HumanSortHistory) == 0 {
				t.Fatal("expected archived Sort")
			}
			old := w.HumanSortHistory[0]
			h, err := old.Read()
			if err != nil {
				t.Fatal(err)
			}
			h.Provenance.Strategy.Base = "alien-strategy"
			w.HumanSortHistory[0] = mustArchiveSort(t, h)
			// The preparation contains the last good composition. Its program is
			// unchanged, but it must not stand in for this altered archived key.
			warm := run()
			cold := validateNativeSourceMatchingWork(s, w.Matching.Callback.Actor, w, r)
			w.HumanSortHistory[0] = old
			if warm == nil || cold == nil || warm.Error() != cold.Error() {
				t.Fatalf("changed historical strategy: prepared %v, standalone %v", warm, cold)
			}
		} else {
			completion = true
		}
	}
	if !human || !completion {
		t.Fatal("requires human Sort and retired founding captures")
	}
}

func TestCapturedFoundingUsesOnePendingReplay(t *testing.T) {
	s := establishedSlotState(t)
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil || len(slot.Work.MatchingHistory) == 0 {
			continue
		}
		p := slot.Work.MatchingHistory[0].borrow()
		if p.Founding == nil || p.NoActionTail == nil {
			continue
		}
		actor := p.Callback.Actor
		refs := newNativeSchedulerReferenceValidator(s, actor, r)
		cp, err := refs.matchingCheckpoint(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		replay := func() {
			if err := replayNativeSourceMatchingNoActionTail(context.Background(), p.NoActionTail, p.Callback, cp, p.Founding.TaskID, p.Founding.ArmyID); err != nil {
				t.Fatal(err)
			}
		}
		full := func() {
			if err := validateNativeSourceMatchedFoundingRecord(s, actor, p, cp); err != nil {
				t.Fatal(err)
			}
		}
		tail, founding := testing.AllocsPerRun(4, replay), testing.AllocsPerRun(4, full)
		t.Logf("tail %.0f founding %.0f", tail, founding)
		if founding > tail+12 {
			t.Fatal("founding reopened the pending task to check satisfaction")
		}
		return
	}
	t.Fatal("expected an archived no-action founding")
}
