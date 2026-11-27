package engine

import (
	"context"
	"reflect"
	"testing"
)

// The End handoff has detached this world. A non-fuel cohort can change
// unit health but cannot retire a scheduler agent. Its idle slot records may
// stay in that enclosing world; standalone callers still need isolation.
func TestEndUnitTrialOwnsRecordsForPotentialDeath(t *testing.T) {
	for _, mode := range []string{"healthy", "fuel", "escaped"} {
		t.Run(mode, func(t *testing.T) {
			state := establishedSlotState(t)
			r, err := runtimeRulesForState(state)
			if err != nil {
				t.Fatal(err)
			}
			state, err = canonicalClone(state)
			if err != nil {
				t.Fatal(err)
			}
			if len(state.Units) == 0 {
				t.Fatal("capture has no unit")
			}
			for _, u := range state.Units {
				if hasEffect(u.Effects, EffectNoFuelThenCrash) {
					t.Fatal("unexpected fuel effect in capture")
				}
			}
			if mode == "fuel" {
				state.Units[0].Effects = append(state.Units[0].Effects, Effect{ID: "fuel", Kind: EffectNoFuelThenCrash})
			}
			w := new(LockedActorWriter)
			s := nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: state.NativeSourceTurn.Events.SelectedActor, purpose: nativeParticipantExecute, processing: true, ownsEndHandoff: true}
			s.sources.actorWriter = w
			if mode == "escaped" {
				w.tiles.escaped = true
			}
			before := state.NativeSourceTurn.Scheduler.Slots
			next, err := s.ownedEndUnitClone(state)
			if err != nil {
				t.Fatal(err)
			}
			cold, err := canonicalClone(state)
			if err != nil || !reflect.DeepEqual(next, cold) {
				t.Fatalf("codec parity: %v", err)
			}
			assertPublishedSliceStorage(t, "State", reflect.ValueOf(next), reflect.ValueOf(cold))
			shared := 0
			for i, slot := range next.NativeSourceTurn.Scheduler.Slots {
				if slot.Work != nil && slot.Work == before[i].Work {
					shared++
				}
			}
			if mode == "healthy" && shared != len(before) {
				t.Fatalf("non-fuel Unit.EndTurn retained %d of %d captured scheduler work records", shared, len(before))
			}
			if mode != "healthy" && shared != 0 {
				t.Fatal("death/escaped cohort borrowed scheduler slots", shared)
			}
			if &next.Units[0] == &state.Units[0] {
				t.Fatal("borrowed mutable unit")
			}
		})
	}
}
