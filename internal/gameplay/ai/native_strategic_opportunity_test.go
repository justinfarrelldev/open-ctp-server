package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestStrategicOpportunityRequiresIdleMatchingAndUsesExactBoardingRequest(t *testing.T) {
	in := ownedRefuelFixture()
	in.SourceCallback = &engine.NativeSourceCallbackReference{Actor: in.Projection.ViewerPlayerID, EventKind: engine.NativeSourceEventProcessMatches, Callback: engine.NativeSourceCallbackMatchResources, EventSerial: 2, FrameGeneration: 6}
	o := &engine.NativeStrategicOpportunity{Kind: engine.CommandEmbark, UnitID: "p", Target: "carrier", TileID: "t1"}
	step, err := planStrategicOpportunity(context.Background(), in, o)
	if err != nil || step.Work == nil || step.Command == nil || step.CommandID != engine.NativeStrategicOpportunityCommandID(*in.SourceCallback) || string(step.Command.Payload) != `{"boarding_version":"ctp2-army-boarding-v1","passenger_unit_ids":["p"],"transport_ids":["carrier"],"unit_id":"p"}` {
		t.Fatalf("proposal %+v %v", step, err)
	}
	in.NativeMatchingTask = &engine.NativeSourceMatchingTask{TaskID: "settle"}
	step, err = planStrategicOpportunity(context.Background(), in, o)
	if err != nil || step.Command != nil || step.Work != nil {
		t.Fatal("opportunity stole a scheduled task", step, err)
	}
}

func TestGovernorInventoryCountsOrbitalArmyOutsideGarrison(t *testing.T) {
	s, _ := ownedGovernorBuildFixture(t)
	in := ownedRallyPassInput(t, s)
	u := &in.Projection.Units[0]
	u.InSpace = true
	u.ArmyID = "orbital"
	u.ReentryTileID = "home"
	u.TileID = ""
	u.ReentryTurns = 2
	frame, err := ObserveOwnedGovernorInventory(context.Background(), in)
	if err != nil || !frame.Known {
		t.Fatal(frame, err)
	}
	for _, member := range frame.Owned {
		if member.ID == u.ID {
			return
		}
	}
	t.Fatal("orbital army omitted")
}
