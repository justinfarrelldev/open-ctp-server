package ai

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestNativeSourceRefuelPlansOnlyFullyAffordableObservedArrival(t *testing.T) {
	ctx := context.Background()
	ownedCity := func(in *ControllerInput) {
		in.Projection.Installations = nil
		in.Projection.Cities = []visibility.CityProjection{{ID: "home-base", OwnerID: "own", TileID: "t1"}}
	}
	for _, tc := range []struct {
		name   string
		change func(*ControllerInput)
		cityID string
		want   bool
	}{
		{name: "owned airfield", want: true},
		{name: "owned city", change: ownedCity, cityID: "home-base", want: true},
		{name: "rebound city", change: ownedCity, cityID: "other-base"},
		{name: "city cannot satisfy an airfield offer", change: ownedCity},
		{name: "unknown airfield", change: func(in *ControllerInput) { in.Projection.Tiles[1].Planning = nil }},
		{name: "first move overrun", change: func(in *ControllerInput) {
			first := true
			in.Projection.Units[0].FirstMove = &first
			in.Projection.Units[0].Movement = 99
		}},
		{name: "affordable prefix not arrival", change: func(in *ControllerInput) {
			in.Projection.Installations[0].TileID = "t2"
			in.Projection.Installations[0].X = 2
		}},
		{name: "disjoint from matched task", change: func(in *ControllerInput) {
			in.NativeMatchingTask = &engine.NativeSourceMatchingTask{TaskID: "matching"}
		}},
		{name: "active move order", change: func(in *ControllerInput) {
			in.Projection.MovementOrders = []engine.MovementOrder{{PlayerID: "own", ArmyID: "stack", UnitID: "a", UnitIDs: []string{"a"}, CommandID: "earlier"}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := ownedRefuelFixture()
			in.Projection.Units[0].ArmyID = "stack"
			in.Projection.Units[0].Fuel.Remaining = 100
			in.Projection.Installations[0].TileID = "t1"
			in.Projection.Installations[0].X = 1
			in.SourceCallback = &engine.NativeSourceCallbackReference{EventKind: engine.NativeSourceEventProcessMatches, Callback: engine.NativeSourceCallbackMatchResources, EventSerial: 17, FrameGeneration: 25}
			old, err := engine.NewAIPlayerWork("own", in.Projection.Turn, 9, []byte(fmt.Sprintf(`{"schema":%q,"unrelated":{"exact":300.50}}`, engine.AIControllerVersion)))
			if err != nil {
				t.Fatal(err)
			}
			in.Work = &old
			if tc.change != nil {
				tc.change(&in)
			}
			step, err := planNativeSourceRefuelOpportunity(ctx, in, &engine.NativeSourceRefuelOpportunity{ArmyID: "stack", UnitID: "a", CityID: tc.cityID})
			if err != nil {
				t.Fatal(err)
			}
			if !tc.want {
				if step.Command != nil || step.Work != nil || step.SourceDisposition != engine.NativeParticipantPolicyUnavailable {
					t.Fatalf("unexpected refuel proposal: %+v", step)
				}
				return
			}
			if step.Command == nil || step.Command.Type != engine.CommandMoveUnit || string(step.Command.Payload) != `{"path":["t1"],"unit_id":"a"}` {
				t.Fatalf("expected distinct ordinary refuel move: %+v", step)
			}
			if step.CommandID != engine.NativeSourceRefuelCommandID(*in.SourceCallback) || step.Work == nil || step.Work.ExpectedSequence != old.Sequence || step.Work.ExpectedHash != old.ContentHash || step.Work.Next.Sequence != old.Sequence+1 || !bytes.Equal(step.Work.Next.Data, old.Data) || step.SourceDisposition != engine.NativeParticipantPolicyProposeBody {
				t.Fatalf("expected one original CAS: %+v", step)
			}
		})
	}
}
