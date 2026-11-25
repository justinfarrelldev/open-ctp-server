package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestNativeActorEventReceiptOnCommandOnly(t *testing.T) {
	in, program := nativeControllerInputFixture(t)
	in.Projection.OwnNativeParticipant.ActorEvents = &engine.NativeActorEvents{}
	step, err := PlanNativeParticipant(context.Background(), in, program)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(step.Work.Next.Data, &root); err != nil || root["native_actor_events"] == nil {
		t.Fatal("native command lost actor event acknowledgement", err)
	}
	in.Projection.OwnNativeParticipant.Phase = engine.NativeParticipantPhaseMap
	step, err = PlanNativeParticipant(context.Background(), in, program)
	if err != nil || step.Work != nil {
		t.Fatal("bookkeeping-only work", err)
	}
}

func TestNativeActorEventReceiptRejectsReboundPriorWork(t *testing.T) {
	in, program := nativeControllerInputFixture(t)
	in.Projection.OwnNativeParticipant.ActorEvents = &engine.NativeActorEvents{}
	step, err := PlanNativeParticipant(context.Background(), in, program)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &step.Work.Next
	in.EventSequence++
	in.Projection.Revision++
	if _, err = PlanNativeParticipant(context.Background(), in, program); err != nil {
		t.Fatal("unchanged heads at new frontier", err)
	}
	in.Projection.OwnNativeParticipant.ActorEvents.Cities = engine.NativeActorEventHead{Count: 1, Revision: in.Projection.Revision - 1, Sequence: in.EventSequence - 1, Digest: in.CatalogHash}
	if _, err = PlanNativeParticipant(context.Background(), in, program); err == nil {
		t.Fatal("postdated fact inserted behind acknowledged frontier")
	}
}
