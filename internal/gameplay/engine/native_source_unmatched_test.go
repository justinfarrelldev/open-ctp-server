package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestNativeUnmatchedPassRequiresExhaustedTraversalWithoutEffects(t *testing.T) {
	cp := retail.ScheduleCheckpoint{Done: true}
	if !nativeSourceNoMatchResult(cp) {
		t.Fatal("exhausted allocation was treated as an unsupported task")
	}
	cp.Allocation.Committed = []retail.Commitment{{GoalID: "g", AgentID: "armed"}}
	if nativeSourceNoMatchResult(cp) {
		t.Fatal("an actual commitment disappeared into an empty pass")
	}
}

func TestNativeSortedNoMatchRetiresPriorWriter(t *testing.T) {
	w := &NativeSourceSchedulerWork{Matching: &NativeSourceMatchingPass{Callback: NativeSourceCallbackReference{FrameGeneration: 10}, Move: &NativeSourceMatchedMove{Complete: true, Steps: make([]NativeSourceCallbackReference, 4)}}}
	before := w.Matching
	p := &NativeSourceMatchingPass{NoMatch: true, Callback: NativeSourceCallbackReference{FrameGeneration: 20}}
	if err := installNativeSourceSortedPass(w, p); err != nil {
		t.Fatal(err)
	}
	if w.Matching != p || len(w.MatchingHistory) != 1 || w.MatchingHistory[0].borrow() == before || w.MatchingHistory[0].borrow().Move == nil {
		t.Fatal("old physical writer lost or aliased")
	}
}

func TestNativeNoMatchKeepsNoncontributingOffer(t *testing.T) {
	cp := retail.ScheduleCheckpoint{Done: true, Cursor: 1, Allocation: retail.Allocation{Plans: []retail.AllocationPlan{{GoalID: "goal", SquadID: "army"}}, StrengthWrites: []retail.AllocationStrengthWrite{{GoalID: "goal", AgentID: "army"}}}}
	if !nativeSourceNoMatchResult(cp) {
		t.Fatal("plan with no contributing units must not block source cycle")
	}
	w := &NativeSourceSchedulerWork{Matching: &NativeSourceMatchingPass{NoMatch: true}, Matches: cp.Allocation.Plans}
	if !nativeSourceMatchingRetired(w) {
		t.Fatal("unsuccessful offer retained a phantom commitment")
	}
	cp.Cursor = 0
	if nativeSourceNoMatchResult(cp) {
		t.Fatal("unvisited plan dropped")
	}
}

func TestNativeMatchingCacheSurvivesNextHumanSort(t *testing.T) {
	w := &NativeSourceSchedulerWork{Matching: &NativeSourceMatchingPass{Human: true, Callback: NativeSourceCallbackReference{FrameGeneration: 11}}, HumanSort: &NativeSourceHumanSort{Callback: NativeSourceCallbackReference{FrameGeneration: 20}}, HumanSortHistory: []*ArchivedHumanSort{mustArchiveSort(t, &NativeSourceHumanSort{Callback: NativeSourceCallbackReference{FrameGeneration: 10}, Checkpoint: freezePassCheckpoint([]byte{})})}}
	if !nativeSourceMatchingInheritedStrength(w) {
		t.Fatal("new Begin sort hid the earlier match's cache source")
	}
	w.HumanSortHistory = nil
	if nativeSourceMatchingInheritedStrength(w) {
		t.Fatal("constructor inherited a future sort's cache")
	}
}
