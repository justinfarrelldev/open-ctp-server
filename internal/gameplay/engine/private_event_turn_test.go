package engine

import (
	"context"
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestPrivateEventTurnWriter(t *testing.T) {
	h := &NativeSourceTurnState{Scheduler: newNativeSourceScheduler(), Events: &NativeSourceEventFrontier{}}
	w := h.Scheduler.Slots[1].Work
	w.Sort = &NativeSourceMatchSort{Checkpoint: freezeSortCheckpoint([]byte{})}
	w.Matching = &NativeSourceMatchingPass{Move: &NativeSourceMatchedMove{BeforeCheckpoint: freezePassCheckpoint([]byte{})}}
	h.Scheduler.Slots[2].Goals = []NativeSourceGoal{{Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{}}}}
	h.Scheduler.Slots[3].Work.HumanSort = &NativeSourceHumanSort{Provenance: &NativeSourceHumanSortProvenance{}}
	got := privateEventWriterTurn(h)
	if !reflect.DeepEqual(got, cloneNativeSourceTurn(h)) {
		t.Fatal("private event writer changed representation")
	}
	if got.Events == h.Events || got.Scheduler.Slots[31].Work != h.Scheduler.Slots[31].Work {
		t.Fatal("private writer must detach FIFO but transfer idle work")
	}
	if w.Sort.Checkpoint.sealed == nil || w.Matching.Move.Steps != nil || h.Scheduler.Slots[2].Goals[0].Evaluation.Explore.Strategy.Overlays != nil {
		t.Fatal("writer normalized input in place")
	}
}

func TestPrivateMatchingFirstWriterTransfersIdleSlot(t *testing.T) {
	h := &NativeSourceTurnState{Scheduler: newNativeSourceScheduler()}
	b := matchingCycleBranches{selected: 1}
	got := b.writerTurn(h)
	if got.Scheduler.Slots[31].Work != h.Scheduler.Slots[31].Work || got.Scheduler.Slots[1].Work == h.Scheduler.Slots[1].Work {
		t.Fatal("first cycle did not split idle/selected ownership")
	}
}

func TestPrivateEventWriterPreservesSignedSettlementValue(t *testing.T) {
	h := &NativeSourceTurnState{Scheduler: newNativeSourceScheduler()}
	negativeZero := math.Copysign(0, -1)
	for _, i := range []int{0, 1} {
		h.Scheduler.Slots[i].Goals = []NativeSourceGoal{{SettlementValue: &negativeZero}}
	}
	next := privateEventWriterSelecting(h, 0)
	for _, i := range []int{0, 1} {
		got := next.Scheduler.Slots[i].Goals[0].SettlementValue
		if got == nil || math.Float64bits(*got) != math.Float64bits(negativeZero) {
			t.Fatalf("slot %d lost negative zero", i)
		}
	}
}

func TestCapturedPrivateEventWriter(t *testing.T) {
	s := capturedBatchState(t)
	h, e := copyOwnedSourceTurnFields(s.NativeSourceTurn)
	if e != nil {
		t.Fatal(e)
	}
	want, got := cloneNativeSourceTurn(h), privateEventWriterTurn(h)
	if !reflect.DeepEqual(want, got) {
		t.Fatal("established writer mismatch")
	}
	cost := func(f func(*NativeSourceTurnState) *NativeSourceTurnState) float64 {
		return testing.AllocsPerRun(3, func() { f(h) })
	}
	old, newCost := cost(cloneNativeSourceTurn), cost(privateEventWriterTurn)
	t.Logf("established writer full -> private: %.0f -> %.0f allocations", old, newCost)
	if newCost >= old {
		t.Fatal("private writer failed to transfer scheduler branches")
	}
}

func TestDispatcherEntryAfterPrivateWriter(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		borrowed, rebound, stale bool
	}{{name: "uninterrupted"}, {name: "borrowed poll", borrowed: true}, {name: "borrowed poll replaced session context", borrowed: true, rebound: true}, {name: "different root", stale: true}} {
		t.Run(tc.name, func(t *testing.T) {
			s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
			if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
				t.Fatal(err)
			}
			prior := s.state.NativeSourceTurn
			token := prior
			if tc.borrowed {
				s.ctx = context.WithValue(context.Background(), struct{}{}, 1)
			}
			dispatcherContext := s.ctx
			if tc.rebound {
				s.ctx = context.Background()
			}
			if tc.stale {
				dup := *prior
				token = &dup
			}
			if err := s.beginAfterPrivateWriter(s.state, dispatcherContext, token); err != nil {
				t.Fatal(err)
			}
			current := s.state.NativeSourceTurn
			if current.Events.Current == nil || prior.Events.Current != nil || (current.Scheduler == prior.Scheduler) != (!tc.stale && !tc.borrowed) {
				t.Fatal("wrong event/scheduler ownership")
			}
		})
	}
}

func TestPrivatePhaseWriterDoesNotPublishTrialAliases(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	old := s.state.NativeSourceTurn
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
	idle := s.state.NativeSourceTurn.Scheduler.Slots[31].Work
	idle.ExecCounts["after"] = 7
	if _, ok := old.Scheduler.Slots[31].Work.ExecCounts["after"]; ok || old.Events.Current.Callback != NativeSourceCallbackFinishBegin {
		t.Fatal("returned a branch of the public input")
	}
}
