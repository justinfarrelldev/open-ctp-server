package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestNativeSettlementTasksEmitOrdinaryCommands(t *testing.T) {
	program, _ := settlementRuntimeProgram(t)
	in := settlementControllerFixture()
	in.Projection.Units = []visibility.UnitProjection{{ID: "founder", OwnerID: in.Projection.ViewerPlayerID, TileID: "4,2", Domain: engine.DomainLand, Movement: 100, Effects: []engine.Effect{{Kind: engine.EffectSettler}}}}
	in.SourceCallback = &engine.NativeSourceCallbackReference{Actor: in.Projection.ViewerPlayerID, Callback: engine.NativeSourceCallbackMatchResources, EventSerial: 3, FrameGeneration: 6}
	unit := in.Projection.Units[0].ID
	for _, tc := range []struct {
		name             string
		task             engine.NativeSourceMatchingTask
		command, payload string
	}{
		{"approach", engine.NativeSourceMatchingTask{OrderID: "ORDER_MOVE", NextTileID: "site", ApproachSettlement: true}, engine.CommandMoveUnit, `{"path":["site"],"unit_id":"founder"}`},
		{"at site", engine.NativeSourceMatchingTask{OrderID: "ORDER_SETTLE", CityName: "City 2"}, engine.CommandFoundCity, `{"city_id":"native-city-next","name":"City 2","unit_id":"founder"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := tc.task
			task.TaskID, task.GoalTypeID, task.UnitID = "next", "LAND", unit
			step, err := planNativeSourceMatchingTask(context.Background(), in, program, &task)
			if err != nil || step.Command == nil || step.Command.Type != tc.command || string(step.Command.Payload) != tc.payload || step.Work == nil || step.SourceDisposition != engine.NativeParticipantPolicyProposeBody {
				t.Fatalf("ordinary settlement proposal %+v, err %v", step, err)
			}
		})
	}
}
