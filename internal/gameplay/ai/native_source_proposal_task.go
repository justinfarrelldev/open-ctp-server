package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func planNativeSourceProposalTask(ctx context.Context, in ControllerInput, task *engine.NativeSourceProposalTask) (NativeParticipantStep, error) {
	step := NativeParticipantStep{SourceDisposition: engine.NativeParticipantPolicyUnavailable}
	ref := in.SourceCallback
	if task == nil || ref == nil || ref.Actor != in.Projection.ViewerPlayerID || ref.SubjectID != task.ReceiverID || !task.SupportsOrderedTerms() || task.Generation == 0 || task.ProposalID == "" || task.Reject && ref.Callback != engine.NativeSourceCallbackRejectProposal || !task.Reject && ref.Callback != engine.NativeSourceCallbackNewProposal {
		return step, nil
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return step, err
	}
	step.Work, err = prepareControllerRootWork(in, root)
	if err != nil {
		return step, err
	}
	kind := engine.CommandProposeAgreement
	var payload json.RawMessage
	if task.Reject {
		kind = engine.CommandRespondAgreement
		payload, err = json.Marshal(map[string]any{"proposal_id": task.ProposalID, "accept": false})
	} else {
		payload, err = nativeSourceProposalPayload(*task)
	}
	if err != nil {
		return step, err
	}
	step.CommandID = fmt.Sprintf("native-proposal:%s:%d:%d", task.ProposalID, ref.ParticipantInvocation, ref.EventSerial)
	step.Command = &Candidate{Type: kind, Payload: payload}
	step.SourceDisposition = engine.NativeParticipantPolicyProposeBody
	return step, nil
}

func planNativeSourceProposalResponse(ctx context.Context, in ControllerInput, task *engine.NativeSourceProposalResponseTask) (NativeParticipantStep, error) {
	var step NativeParticipantStep
	if in.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || in.SourceCallback != nil || task == nil ||
		task.ReceiverID != in.Projection.ViewerPlayerID || task.ProposalID == "" || task.Generation == 0 || task.ShownSerial == 0 && task.Stage == "" {
		return step, engine.ErrNativeSourceFrameUnavailable
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return step, err
	}
	step.Work, err = prepareControllerRootWork(in, root)
	if err != nil {
		return step, err
	}
	kind, payload, err := task.OrdinaryBody()
	if err != nil {
		return step, err
	}
	step.CommandID = task.CommandID()
	step.Command = &Candidate{Type: kind, Payload: payload}
	step.SourceDisposition = engine.NativeParticipantPolicyProposeBody
	return step, nil
}

func nativeSourceProposalPayload(task engine.NativeSourceProposalTask) (json.RawMessage, error) {
	payload := map[string]any{"proposal_id": task.ProposalID, "target_player_id": task.ReceiverID, "kind": task.Kind}
	if task.AdvanceID != "" {
		payload["advance_id"] = task.AdvanceID
	}
	if task.Pollution != 0 {
		payload["argument"] = engine.DiplomaticTermArgument{Pollution: &task.Pollution}
	}
	if task.Gold != 0 {
		payload["argument"] = engine.DiplomaticTermArgument{Gold: &task.Gold}
	}
	if task.SecondKind != "" {
		payload["initial_second"] = engine.DiplomaticTerm{Kind: task.SecondKind}
	}
	return json.Marshal(payload)
}
