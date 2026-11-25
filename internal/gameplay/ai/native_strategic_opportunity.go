package ai

import (
	"context"
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func planStrategicOpportunity(ctx context.Context, in ControllerInput, o *engine.NativeStrategicOpportunity) (NativeParticipantStep, error) {
	step := NativeParticipantStep{SourceDisposition: engine.NativeParticipantPolicyUnavailable}
	ref := in.SourceCallback
	if o == nil || ref == nil || ref.Actor != in.Projection.ViewerPlayerID || ref.EventKind != engine.NativeSourceEventProcessMatches || ref.Callback != engine.NativeSourceCallbackMatchResources || in.NativeMatchingTask != nil || in.NativeBombardOpportunity != nil || in.NativeRefuelOpportunity != nil {
		return step, nil
	}
	root, err := idleOpportunityWork(ctx, in)
	if root == nil || err != nil {
		return step, err
	}
	raw, err := engine.NormalizeNativeSourceBodyPayload(o.Kind, o.Payload())
	if err != nil {
		return step, err
	}
	work, err := prepareNativeCommandWork(in, root)
	if err != nil {
		return step, err
	}
	return NativeParticipantStep{SourceDisposition: engine.NativeParticipantPolicyProposeBody, Command: &Candidate{Type: o.Kind, Payload: raw}, CommandID: engine.NativeStrategicOpportunityCommandID(*ref), Work: work}, nil
}

// An opportunity never steals a private reservation or advances its checkpoint.
func idleOpportunityWork(ctx context.Context, in ControllerInput) (map[string]json.RawMessage, error) {
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return nil, err
	}
	if err := validateControllerTaskResources(ctx, in, root); err != nil {
		return nil, err
	}
	for _, key := range []string{schedulerRuntimeWorkKey, ownedTransportWorkKey, ownedRefuelWorkKey, ownedRallyGroupWorkKey, ownedRallyPassWorkKey} {
		if _, present := root[key]; present {
			return nil, nil
		}
	}
	return root, nil
}
