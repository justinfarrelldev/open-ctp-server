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
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return step, err
	}
	if err := validateControllerTaskResources(ctx, in, root); err != nil {
		return step, err
	}
	// No private task or outstanding physical reservation can share this body.
	for _, key := range []string{schedulerRuntimeWorkKey, ownedTransportWorkKey, ownedRefuelWorkKey, ownedRallyGroupWorkKey, ownedRallyPassWorkKey} {
		if _, present := root[key]; present {
			return step, nil
		}
	}
	payload, err := json.Marshal(map[string]string{"unit_id": offer.UnitID, "target_tile_id": offer.TargetTileID})
	if err != nil {
		return step, err
	}
	payload, err = engine.NormalizeNativeSourceBodyPayload(engine.CommandBombard, payload)
	if err != nil {
		return step, err
	}
	work, err := prepareControllerRootWork(in, root)
	if err != nil {
		return step, err
	}
	return NativeParticipantStep{Command: &Candidate{Type: engine.CommandBombard, Payload: payload}, CommandID: engine.NativeSourceBombardCommandID(*ref), Work: work, SourceDisposition: engine.NativeParticipantPolicyProposeBody}, nil
}
