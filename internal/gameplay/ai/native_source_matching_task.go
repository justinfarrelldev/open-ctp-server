package ai

import (
	"context"
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Maps an actual OWN pending source task to one ordinary proposal. This neither
// executes the task nor admits its command: the engine-origin request and locked
// original-work CAS independently reexecute the source decision at submission.
func planNativeSourceMatchingTask(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram, task *engine.NativeSourceMatchingTask) (NativeParticipantStep, error) {
	step := NativeParticipantStep{SourceDisposition: engine.NativeParticipantPolicyUnavailable}
	if in.SourceCallback == nil || in.SourceCallback.Callback != engine.NativeSourceCallbackMatchResources || task == nil || (task.OrderID != "ORDER_SETTLE" && task.OrderID != "ORDER_MOVE") || task.TaskID == "" || task.UnitID == "" {
		return step, nil
	}
	definition, known := program.Record("Goal", task.GoalTypeID)
	if !known {
		return step, nil
	}
	if task.ApproachSettlement {
		target := definition.Record.FirstValue("TargetType")
		if task.OrderID != "ORDER_MOVE" || definition.Record.FirstValue("Execute") != "ORDER_SETTLE" || (target != "SettleLand" && target != "SettleSea") {
			return step, nil
		}
	} else if definition.Record.FirstValue("Execute") != task.OrderID {
		return step, nil
	}
	own := false
	for _, unit := range in.Projection.Units {
		if unit.ID == task.UnitID && unit.OwnerID == in.Projection.ViewerPlayerID {
			own = true
			break
		}
	}
	if !own {
		return step, nil
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return step, err
	}
	work, err := prepareNativeCommandWork(in, root)
	if err != nil {
		return step, err
	}
	kind := engine.CommandFoundCity
	var payload json.RawMessage
	if task.SupportAction != nil {
		if !(task.GoalTypeID == "GOAL_CHOKEPOINT" && task.OrderID == "ORDER_MOVE" && task.SupportAction.Kind == engine.CommandMoveUnit || task.GoalTypeID == "GOAL_SETTLE_LAND" && task.OrderID == "ORDER_SETTLE") || task.SupportAction.UnitID != task.UnitID {
			return step, nil
		}
		kind, payload = task.SupportAction.Kind, task.SupportAction.Payload()
	} else if task.OrderID == "ORDER_MOVE" {
		if task.NextTileID == "" {
			return step, nil
		}
		kind = engine.CommandMoveUnit
		payload, err = json.Marshal(map[string]any{"unit_id": task.UnitID, "path": []string{task.NextTileID}})
	} else {
		if task.CityName == "" {
			return step, nil
		}
		payload, err = json.Marshal(engine.FoundCityPayload{UnitID: task.UnitID, CityID: "native-city-" + task.TaskID, Name: task.CityName})
	}
	if err != nil {
		return step, err
	}
	payload, err = engine.NormalizeNativeSourceBodyPayload(kind, payload)
	if err != nil {
		return step, err
	}
	step.Command = &Candidate{Type: kind, Payload: payload}
	step.Work = work
	step.CommandID = engine.NativeSourceMatchingCommandID(task.TaskID, *in.SourceCallback)
	step.SourceDisposition = engine.NativeParticipantPolicyProposeBody
	return step, nil
}
