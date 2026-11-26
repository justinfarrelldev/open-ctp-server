package engine

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestCopyOwnedStateFieldsPreservesJSONOwnership(t *testing.T) {
	state := nativeSourceCallbackCopyFixture()
	legacy, err := copyJSONValue(reflect.ValueOf(state))
	if err != nil {
		t.Fatal(err)
	}
	got, err := copyOwnedStateFields(state)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, legacy.Interface().(State)) {
		t.Fatal("owned callback copy differs from the existing JSON-semantic copy")
	}
	got.NativeSourceTurn.Events.Queue[0].Actor = "other"
	slot := &got.NativeSourceTurn.Scheduler.Slots[0]
	slot.Goals[0].Evaluation.Unavailable = "other"
	*slot.Goals[0].SettlementValue = 9
	slot.Work.PrunedCounts["goal"] = 9
	original := state.NativeSourceTurn.Scheduler.Slots[0]
	if state.NativeSourceTurn.Events.Queue[0].Actor != "actor" || original.Goals[0].Evaluation.Unavailable != "unobserved-target" || *original.Goals[0].SettlementValue != 1 || original.Work.PrunedCounts["goal"] != 0 {
		t.Fatal("trial writes escaped into borrowed callback state")
	}
}

func TestCopyOwnedStateFieldsPreservesCodecRejections(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*NativeSourceTurnState)
	}{
		{"null slots", func(turn *NativeSourceTurnState) { turn.Scheduler.Slots = nil }},
		{"null goals", func(turn *NativeSourceTurnState) { turn.Scheduler.Slots[0].Goals = nil }},
		{"null new goals", func(turn *NativeSourceTurnState) { turn.Scheduler.Slots[0].NewGoals = nil }},
		{"null squads in nested work", func(turn *NativeSourceTurnState) { turn.Scheduler.Slots[0].Work.Squads = nil }},
		{"invalid nested event link", func(turn *NativeSourceTurnState) { turn.Events.LegacyTriggerLinkVersion = "unknown" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := nativeSourceCallbackCopyFixture()
			tc.mutate(state.NativeSourceTurn)
			_, want := copyJSONValue(reflect.ValueOf(state))
			_, got := copyOwnedStateFields(state)
			if want == nil || got == nil || got.Error() != want.Error() {
				t.Fatalf("got error %v; want codec rejection %v", got, want)
			}
		})
	}
}

func nativeSourceCallbackCopyFixture() State {
	value := 1.0
	return State{NativeSourceTurn: &NativeSourceTurnState{
		Version: "native\xffsource",
		Events:  &NativeSourceEventFrontier{Queue: []NativeSourceEvent{{Actor: "actor"}}},
		Scheduler: &NativeSourceSchedulerState{
			NeededTransport: []int32{},
			Slots: []NativeSourceSchedulerSlot{{
				Goals: []NativeSourceGoal{{
					SettlementValue: &value,
					Evaluation:      &NativeSourceGoalEvaluation{Unavailable: "unobserved-target"},
				}},
				NewGoals: []NativeSourceGoal{},
				Work:     newNativeSourceSchedulerWork("goal"),
			}},
		},
	}}
}

func BenchmarkNativeSourceCloneTrialGoalRoster(b *testing.B) {
	state := nativeSourceCallbackCopyFixture()
	slot := &state.NativeSourceTurn.Scheduler.Slots[0]
	goal := slot.Goals[0]
	for range 256 {
		slot.Goals = append(slot.Goals, goal)
	}
	s := nativeSourceResolutionSession{ctx: context.Background(), state: &state, runtime: &rules.RuntimeRules{NativeSourceEventsVersion: rules.NativeSourceEventsVersion}}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := s.cloneTrial(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestCopyOwnedGoalEvaluationMatchesCodec(t *testing.T) {
	for _, tc := range []struct {
		name string
		eval *NativeSourceGoalEvaluation
	}{
		{"nil", nil},
		{"exploration", &NativeSourceGoalEvaluation{Callback: NativeSourceCallbackReference{Actor: "p\xff"}, Explore: &NativeSourceExploreDecision{Strategy: rules.OriginalAIRetainedStrategy{Overlays: []string{"o\xff"}}}}},
		{"escaped bound", &NativeSourceGoalEvaluation{Unavailable: strings.Repeat("<", 1400)}},
		{"invalid strength", &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{NeededWitness: retail.Strength{Defense: math.NaN()}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := reflect.ValueOf(tc.eval)
			want, e := jsonCodecCopy(value)
			got, err := copyJSONValue(value)
			if e != nil {
				if err == nil || err.Error() != e.Error() {
					t.Fatalf("%v != %v", err, e)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got.Interface(), want.Interface()) {
				t.Fatalf("copy differs from codec: %v", err)
			}
			if tc.eval != nil && tc.eval.Explore != nil {
				got.Interface().(*NativeSourceGoalEvaluation).Explore.Strategy.Overlays[0] = "changed"
				if tc.eval.Explore.Strategy.Overlays[0] == "changed" {
					t.Fatal("shared exploration strategy")
				}
			}
		})
	}
}
func TestCopyOwnedGoalEvaluationAvoidsNestedDecoding(t *testing.T) {
	value := reflect.ValueOf(&NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{}})
	codec := testing.AllocsPerRun(10, func() {
		if _, err := jsonCodecCopy(value); err != nil {
			t.Fatal(err)
		}
	})
	typed := testing.AllocsPerRun(10, func() {
		if _, err := copyJSONValue(value); err != nil {
			t.Fatal(err)
		}
	})
	if typed >= codec/2 {
		t.Fatalf("typed copy allocations %.0f, codec %.0f", typed, codec)
	}
}

func TestNativeSourceCallbackReferenceTypedCopy(t *testing.T) {
	ref := NativeSourceCallbackReference{SubjectID: "subject", Actor: "player\xff", EventSerial: 42}
	value := reflect.ValueOf(ref)
	want, err := jsonCodecCopy(value)
	if err != nil {
		t.Fatal(err)
	}
	allocations := testing.AllocsPerRun(10, func() {
		got, err := ownedSourceTurnCopier.CopyReflect(value)
		if err != nil || got.Interface().(NativeSourceCallbackReference) != want.Interface().(NativeSourceCallbackReference) {
			t.Fatal("reference mismatch", err)
		}
	})
	if allocations > 8 {
		t.Fatalf("typed scalar reference required %.0f allocations", allocations)
	}
}
