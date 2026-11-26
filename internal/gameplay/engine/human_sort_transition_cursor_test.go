package engine

import (
	"context"
	"testing"
)

func TestHumanSortTransitionUsesOneCursorRead(t *testing.T) {
	state := establishedSlotState(t)
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range state.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil || w.HumanSort == nil {
			continue
		}
		links, err := nativeSourceHumanSortHistoryLinks(w)
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range links {
			if link.next == nil {
				continue
			}
			actor := link.sorted.Callback.Actor
			refs := newNativeSchedulerReferenceValidator(state, actor, r)
			if _, err := refs.readActorCursor(); err != nil {
				t.Fatal(err)
			}
			run := func(prepared bool) {
				v := refs
				if !prepared {
					v = newNativeSchedulerReferenceValidator(state, actor, r)
				}
				if _, err := v.humanSortTransition(context.Background(), w, link.sorted, link.previous, link.next); err != nil {
					t.Fatal(err)
				}
			}
			run(false)
			cold := testing.AllocsPerRun(5, func() { run(false) })
			warm := testing.AllocsPerRun(5, func() { run(true) })
			if warm >= cold {
				t.Fatalf("ignored prepared cursor: %.0f vs %.0f", warm, cold)
			}
			t.Logf("allocations %.0f vs %.0f", warm, cold)
			bad := *link.next
			bad.Callback.CallbackOrdinal++
			if _, err := refs.humanSortTransition(context.Background(), w, link.sorted, link.previous, &bad); err == nil {
				t.Fatal("accepted corrupt successor")
			}
			ctx := &humanSortReplayCheckContext{Context: context.Background(), change: func() {
				p, _ := playerByIDValue(state, actor)
				nationForID(&state, p.NationID).NativeParticipant.Genesis.InitialStrategy.Base = "rebound"
			}}
			if _, err := newNativeSchedulerReferenceValidator(state, actor, r).humanSortTransition(ctx, w, link.sorted, link.previous, link.next); err == nil || ctx.checks < 2 {
				t.Fatal("lost live cursor mutation", ctx.checks, err)
			}
			return
		}
	}
	t.Fatal("missing captured Sort transition")
}
