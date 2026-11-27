package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestSlotHumanReplayIsScopedToUninterruptedValidation(t *testing.T) {
	ctx := context.Background()
	id := retail.ScheduleIdentity{GameID: 811}
	in := retail.AllocationInput{Squads: []retail.AllocationSquad{{ID: "owned"}}}
	p, e := newNativeSourceHumanMatching(ctx, id, in, NativeSourceCallbackReference{})
	if e != nil {
		t.Fatal(e)
	}
	v := nativeSchedulerReferenceValidator{humanReplay: new(slotHumanReplay)}
	a, e := v.readHumanPass(ctx, p, id)
	if e != nil {
		t.Fatal(e)
	}
	b, e := v.readHumanPass(ctx, p, id)
	if e != nil || !b.sameInput(in) || v.humanReplay.next != 1 {
		t.Fatal("successful replay not reused", e)
	}
	a.owned().Input.Squads[0].ID = "alien"
	if !b.sameInput(in) {
		t.Fatal("mutable replay escaped")
	}
	other := id
	other.Pass++
	if _, e := v.readHumanPass(ctx, p, other); e == nil {
		t.Fatal("accepted different identity")
	}
	setPassByte(&p.Checkpoint, len(p.Checkpoint.raw)-1, '!')
	borrowed, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, e := v.readHumanPass(borrowed, p, id); e == nil {
		t.Fatal("borrowed context carried replay")
	}
	v.humanReplay = new(slotHumanReplay)
	if _, e := v.readHumanPass(ctx, p, id); e == nil {
		t.Fatal("new scan accepted corrupt bytes")
	}
}
