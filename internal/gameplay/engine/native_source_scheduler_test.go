package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceSchedulerGoalCursorEvidence(t *testing.T) {
	state, runtime := nativeSourceSettleTargetsFixture(t)
	cursor := state.Nations[0].NativeParticipant
	scheduler := state.NativeSourceTurn.Scheduler
	slot := &scheduler.Slots[1]
	state.NativeSourceTurn.Events = &NativeSourceEventFrontier{NextSerial: 2}
	state.NativeSourceTurn.Generation = 1
	ordinal, _ := nativeSourceCallbackOrdinal(NativeSourceEventBeginTurn, NativeSourceCallbackSettleTargets)
	goal := NativeSourceGoal{TypeID: "LAND", Created: NativeSourceCallbackReference{
		Actor: cursor.PlayerID, EventActor: cursor.PlayerID, NativeIdentityHash: cursor.NativeIdentityHash,
		Version: rules.NativeSourceEventsVersion, RulesHash: state.Rules.ContentHash, ProgramHash: runtime.NativeController.CatalogHash,
		FrameTurn: cursor.Genesis.Turn, FrameGeneration: 1, FrameStage: NativeSourceStageCallback,
		EventSerial: 1, EventKind: NativeSourceEventBeginTurn, Callback: NativeSourceCallbackSettleTargets,
		CallbackOrdinal: ordinal, ParticipantInvocation: cursor.Invocation,
	}}

	measure := func(count int) float64 {
		slot.NewGoals = nil
		for i := 1; i <= count; i++ {
			goal.Sequence = uint64(i)
			slot.NewGoals = append(slot.NewGoals, goal)
		}
		scheduler.NextGoalSequence = goal.Sequence + 1
		return testing.AllocsPerRun(3, func() {
			if err := validateNativeSourceSchedulerState(state, runtime); err != nil {
				t.Fatal(err)
			}
		})
	}
	one, many := measure(1), measure(32)
	t.Logf("allocations: one=%.0f 32=%.0f", one, many)
	// Typed goal lookups still allocate. A full participant validation per goal does not fit this budget.
	if many-one > 31*12 {
		t.Errorf("31 additional goals added %.0f allocations (one=%.0f many=%.0f)", many-one, one, many)
	}
	last := &slot.NewGoals[len(slot.NewGoals)-1]
	last.Created.NativeIdentityHash = "changed"
	if validateNativeSourceSchedulerState(state, runtime) == nil {
		t.Fatal("accepted changed identity on later goal")
	}
	last.Created.NativeIdentityHash = cursor.NativeIdentityHash
	// Slot membership alone is insufficient evidence of actor identity.
	alias := state.Players[0]
	alias.ID = "different-actor"
	state.Players = append(state.Players, alias)
	last.Created.Actor, last.Created.EventActor = alias.ID, alias.ID
	if validateNativeSourceSchedulerState(state, runtime) == nil {
		t.Fatal("accepted another actor using the same slot and cursor")
	}
	state.Players = state.Players[:len(state.Players)-1]
	last.Created.Actor, last.Created.EventActor = cursor.PlayerID, cursor.PlayerID
	cursor.NativeIdentityHash = "changed"
	if validateNativeSourceSchedulerState(state, runtime) == nil {
		t.Fatal("reused stale participant evidence across validations")
	}
}
