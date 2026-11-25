package ai

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestBombardAdjacentEnemiesSourcePolicyUsesOriginalWorkCAS(t *testing.T) {
	in := ownedRefuelFixture()
	in.SourceCallback = &engine.NativeSourceCallbackReference{Actor: in.Projection.ViewerPlayerID, EventKind: engine.NativeSourceEventProcessMatches, Callback: engine.NativeSourceCallbackMatchResources, EventSerial: 17, FrameGeneration: 25}
	old, err := engine.NewAIPlayerWork(in.Projection.ViewerPlayerID, in.Projection.Turn, 9, []byte(fmt.Sprintf(`{"schema":%q,"unrelated":{"exact":300.50}}`, engine.AIControllerVersion)))
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &old
	offer := &engine.NativeSourceBombardOpportunity{ArmyID: "stack", UnitID: "a", TargetTileID: "t1"}
	step, err := planNativeSourceBombardOpportunity(context.Background(), in, offer)
	if err != nil {
		t.Fatal(err)
	}
	if step.SourceDisposition != engine.NativeParticipantPolicyProposeBody || step.Command == nil || step.Command.Type != engine.CommandBombard || string(step.Command.Payload) != `{"target_tile_id":"t1","unit_id":"a"}` || step.CommandID != engine.NativeSourceBombardCommandID(*in.SourceCallback) {
		t.Fatalf("no exact ordinary bombard body: %+v", step)
	}
	if step.Work == nil || step.Work.ExpectedSequence != old.Sequence || step.Work.ExpectedHash != old.ContentHash || step.Work.Next.Sequence != old.Sequence+1 || !bytes.Equal(step.Work.Next.Data, old.Data) {
		t.Fatalf("no unchanged-content CAS: %+v", step.Work)
	}
	in.NativeMatchingTask = &engine.NativeSourceMatchingTask{TaskID: "matching"}
	step, err = planNativeSourceBombardOpportunity(context.Background(), in, offer)
	if err != nil || step.SourceDisposition != engine.NativeParticipantPolicyUnavailable || step.Command != nil || step.Work != nil {
		t.Fatalf("matched task shared the opportunity body: %+v %v", step, err)
	}
}
