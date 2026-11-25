package ai

import (
	"context"
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func planNativeSourceBombardOpportunity(ctx context.Context, in ControllerInput, offer *engine.NativeSourceBombardOpportunity) (NativeParticipantStep, error) {
	step := NativeParticipantStep{SourceDisposition: engine.NativeParticipantPolicyUnavailable}
	ref := in.SourceCallback
	if offer == nil || ref == nil || ref.Actor != in.Projection.ViewerPlayerID || in.NativeMatchingTask != nil || in.NativeRefuelOpportunity != nil || ref.EventKind != engine.NativeSourceEventProcessMatches || ref.Callback != engine.NativeSourceCallbackMatchResources {
		return step, nil
	}
	root, err := idleOpportunityWork(ctx, in)
	if root == nil || err != nil {
		return step, err
	}
	payload, err := json.Marshal(map[string]string{"unit_id": offer.UnitID, "target_tile_id": offer.TargetTileID})
	if err != nil {
		return step, err
	}
	payload, err = engine.NormalizeNativeSourceBodyPayload(engine.CommandBombard, payload)
	if err != nil {
		return step, err
	}
	work, err := prepareNativeCommandWork(in, root)
	if err != nil {
		return step, err
	}
	return NativeParticipantStep{Command: &Candidate{Type: engine.CommandBombard, Payload: payload}, CommandID: engine.NativeSourceBombardCommandID(*ref), Work: work, SourceDisposition: engine.NativeParticipantPolicyProposeBody}, nil
}
