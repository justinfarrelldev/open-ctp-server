package engine

import (
	"reflect"
	"testing"
)

func TestCopyNativeSourceCallbackStatePreservesJSONOwnership(t *testing.T) {
	state := nativeSourceCallbackCopyFixture()
	legacy, err := copyJSONValue(reflect.ValueOf(state))
	if err != nil {
		t.Fatal(err)
	}
	got, err := copyNativeSourceCallbackState(state)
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

func TestCopyNativeSourceCallbackStatePreservesCodecRejections(t *testing.T) {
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
			_, got := copyNativeSourceCallbackState(state)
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
