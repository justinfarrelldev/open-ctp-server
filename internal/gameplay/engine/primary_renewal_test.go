package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestPrimaryRenewalCopiesSelectedSlot(t *testing.T) {
	s := phaseTailSession(t)
	h := s.state.NativeSourceTurn
	h.Scheduler = newNativeSourceScheduler()
	prior, err := copyOwnedSourceTurnFields(h)
	if err != nil {
		t.Fatal(err)
	}
	const selected = 1
	for _, mode := range []string{"owned", "foreign-change", "borrowed", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			s.ctx = context.Background()
			next := cloneNativeSourceTurn(prior)
			s.state.NativeSourceTurn = next
			next.Scheduler.Slots[selected].Work.TotalAgents++
			switch mode {
			case "foreign-change":
				next.Scheduler.Slots[2].Work.TotalAgents++
			case "invalid":
				next.Scheduler.Slots[selected].Goals = nil
			case "borrowed":
				s.ctx = struct{ context.Context }{s.ctx}
			}
			want, werr := copyOwnedSourceTurnFields(next)
			err := s.renewAfterSchedulerPrimary(prior.Scheduler, selected)
			if mode == "invalid" {
				if err == nil || werr == nil || err.Error() != werr.Error() || s.state.NativeSourceTurn != next {
					t.Fatal(err, werr)
				}
				return
			}
			got := s.state.NativeSourceTurn
			if err != nil || werr != nil || !reflect.DeepEqual(want, got) {
				t.Fatal("renewal differs", err, werr)
			}
			if got.Scheduler.Slots[selected].Work == next.Scheduler.Slots[selected].Work || (got.Scheduler.Slots[2].Work == prior.Scheduler.Slots[2].Work) != (mode == "owned") {
				t.Fatal("incorrect slot ownership")
			}
		})
	}
}
