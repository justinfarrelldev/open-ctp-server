package engine

import (
	"context"
	"testing"
)

func TestCallbackGenerationAdvanceValidatesSchedulerOnce(t *testing.T) {
	s := unrankedMatchingFixture(t)
	orig := *s.state
	h := orig.NativeSourceTurn
	next := *h
	next.Generation++
	candidate := orig
	candidate.NativeSourceTurn = &next
	if err := validateNativeSourceTurn(candidate, s.runtime); err != nil {
		t.Fatal(err)
	}
	baseline := testing.AllocsPerRun(4, func() {
		if err := validateNativeSourceTurn(orig, s.runtime); err != nil {
			t.Fatal(err)
		}
		if err := validateNativeSourceTurn(candidate, s.runtime); err != nil {
			t.Fatal(err)
		}
	})
	measured := testing.AllocsPerRun(4, func() {
		v := orig
		if err := enterNativeSourceFrameContext(context.Background(), &v, h.Stage, h.Actor, s.runtime); err != nil {
			t.Fatal(err)
		}
		if *v.NativeSourceTurn != next {
			t.Fatal("wrong generation frontier")
		}
	})
	t.Logf("generation-only: %.0f vs %.0f allocations", measured, baseline)
	if measured >= baseline*.8 {
		t.Fatal("unchanged scheduler validated twice")
	}
	wrong := next
	wrong.Actor = "different"
	if generationOnlyCallbackAdvance(orig, &wrong) {
		t.Fatal("shared admission across actor change")
	}
	e := *h.Events.Current
	e.Kind, e.Callback = NativeSourceEventBeginTurn, NativeSourceCallbackPlayerBegin
	queue := *h.Events
	queue.Current = &e
	special := *h
	special.Events = &queue
	sensitive := orig
	sensitive.NativeSourceTurn = &special
	candidateHeader := special
	candidateHeader.Generation++
	if generationOnlyCallbackAdvance(sensitive, &candidateHeader) {
		t.Fatal("admitted transient begin invocation after its exact generation")
	}
	w := h.Scheduler.Slots[1].Work
	saved := w.Matching
	w.Matching = &NativeSourceMatchingPass{Batch: &NativeSourceMoveBatch{WorkBase: &NativeSourceBatchWork{}}, Callback: NativeSourceCallbackReference{FrameGeneration: h.Generation}}
	if !generationOnlyCallbackAdvance(orig, &next) || generationDependentSlots(h)&2 == 0 {
		t.Fatal("admitted generation-bound batch")
	}
	w.Matching = saved
	h.Scheduler.Slots[2].NewGoals = []NativeSourceGoal{{}}
	if err := enterNativeSourceFrameContext(context.Background(), &orig, h.Stage, h.Actor, s.runtime); err == nil || orig.NativeSourceTurn != h {
		t.Fatal("published invalid scheduler")
	}
}

func TestGenerationWriterSelectsOnlyDependentSlots(t *testing.T) {
	s := unrankedMatchingFixture(t)
	h := s.state.NativeSourceTurn
	for i := range h.Scheduler.Slots {
		h.Scheduler.Slots[i].Work = nil
	}
	for _, idx := range []int{2, 7, 31} {
		h.Scheduler.Slots[idx].Work = &NativeSourceSchedulerWork{Matching: &NativeSourceMatchingPass{Batch: &NativeSourceMoveBatch{}, Callback: NativeSourceCallbackReference{FrameGeneration: h.Generation}}}
	}
	// A pre-extension batch has no live work head. A batch validated at a later
	// generation cannot have a pending checkpoint: that demands exact generation.
	h.Scheduler.Slots[7].Work.Matching.Batch.WorkBase = &NativeSourceBatchWork{}
	h.Scheduler.Slots[31].Work.Matching.Batch.WorkBase = &NativeSourceBatchWork{}
	h.Scheduler.Slots[31].Work.Matching.Callback.FrameGeneration--
	for _, idx := range []int{4, 5} {
		p := &NativeSourceMatchingPass{Paired: &NativeSourcePairedMatch{}}
		if idx == 4 {
			p.Move = &NativeSourceMatchedMove{}
		}
		h.Scheduler.Slots[idx].Work = &NativeSourceSchedulerWork{Matching: p}
	}
	if got := generationDependentSlots(h); got != 1<<7|1<<5 {
		t.Fatalf("slots=%032b", got)
	}
}
